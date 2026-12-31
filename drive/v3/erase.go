package v3

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/countwords"
	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/meant"
)

// What was deleted for good is kept 25 days for the administrator to bring back
// (purged.go, restore.go), and takes the server's disk meanwhile. They see here
// how much that is, and can have it erased now rather than wait for its days:
// it can't be brought back from then on. What a hold or a retention rule keeps
// stays, asked in the very write that would let go of it, so also of one placed
// after they looked; and nothing goes that was deleted since. So with the shared
// drives deleted in those days, which hold their room as well (erase_drives.go).

// seenDeleted is what of the deleted items was there when they were counted: a
// time, and the last row of purged_files. A large deletion writes its rows with
// the time it began, so that the time alone would take what came after. The
// shared drives are each named (mark): one that waited for its turn to be
// deleted was so after its time says.
type seenDeleted struct {
	time   string
	row    int64
	drives []string
}

func (seen seenDeleted) String() string {
	written := seen.time + "/" + strconv.FormatInt(seen.row, 10)
	if len(seen.drives) > 0 {
		written += "/" + strings.Join(seen.drives, ".")
	}
	return written
}

func readSeenDeleted(written string) (seenDeleted, error) {
	at, rest, _ := strings.Cut(written, "/")
	row, marks, named := strings.Cut(rest, "/")
	last, err := strconv.ParseInt(row, 10, 64)
	parsed, unread := time.Parse(time.RFC3339, at)
	if err != nil || unread != nil {
		return seenDeleted{}, invalid("Give upTo as storage.deleted answered it.")
	}
	seen := seenDeleted{time: parsed.UTC().Format(timeLayout), row: last}
	if named {
		seen.drives = strings.Split(marks, ".")
	}
	return seen, nil
}

// ofThem is the condition of purged_files for what was seen.
const ofThem = `organization_id = ? AND purged_time <= ? AND rowid <= ?`

func (seen seenDeleted) of(person member) []any {
	return []any{person.organizationID, seen.time, seen.row}
}

// countDeleted counts what was seen: the files and the shared drives, and what
// they take that nothing else has, those that are kept past their days apart.
func (api *API) countDeleted(ctx context.Context, person member, seen seenDeleted) (counted storageDeletedWire, err error) {
	drives, err := seen.drivesOf(ctx, api.store.DB(), person)
	if err != nil {
		return counted, err
	}
	counted, err = api.countKept(ctx, drives, ofThem, seen.of(person)...)
	counted.UpTo = seen.String()
	return counted, err
}

// ErasableBytes is what the files deleted for good and the deleted shared drives
// take that an administrator can erase now, for the notice of a disk almost full.
func (api *API) ErasableBytes(ctx context.Context) (int64, error) {
	drives, err := deletedDrives(ctx, api.store.DB(), "")
	if err != nil {
		return 0, err
	}
	counted, err := api.countKept(ctx, drives, `1 = 1`)
	return counted.Bytes + counted.DriveBytes - counted.KeptBytes - counted.KeptDriveBytes, err
}

// countKept counts the files a condition of purged_files names and some deleted
// drives. What a drive holds that one of the files has too is the drives'.
func (api *API) countKept(ctx context.Context, drives []deletedDrive, which string, of ...any) (counted storageDeletedWire, err error) {
	db := api.store.DB()
	ids, err := idsOf(ctx, db, `SELECT id FROM purged_files WHERE `+which+` AND `+ofContent, of...)
	if err != nil || len(ids)+len(drives) == 0 {
		return counted, err
	}
	names := make([]string, len(drives))
	for at, drive := range drives {
		names[at] = drive.id
	}
	counted.Files, counted.Drives = int64(len(ids)), int64(len(drives))
	if counted.Bytes, counted.DriveBytes, err = bytesOfBoth(ctx, db, ids, names); err != nil {
		return counted, err
	}
	deciding, err := api.keeper(ctx, db)
	if err != nil || deciding == nil {
		return counted, err
	}
	now, going := time.Now(), []string{}
	for _, id := range ids {
		until, _, err := deciding.untilOf(ctx, id)
		if err != nil {
			return counted, err
		}
		if !until.After(now) {
			going = append(going, id)
		}
	}
	left, err := api.goingDrives(ctx, drives, now)
	if err != nil {
		return counted, err
	}
	bytes, driveBytes, err := bytesOfBoth(ctx, db, going, left)
	counted.KeptFiles, counted.KeptBytes = counted.Files-int64(len(going)), counted.Bytes-bytes
	counted.KeptDrives, counted.KeptDriveBytes = counted.Drives-int64(len(left)), counted.DriveBytes-driveBytes
	return counted, err
}

// getDeletedStorage answers what is deleted for good and kept, as it stands now.
func (api *API) getDeletedStorage(response http.ResponseWriter, request *http.Request, person member) {
	seen := seenDeleted{time: Now()}
	err := api.store.DB().QueryRowContext(request.Context(), `SELECT COALESCE(MAX(rowid), 0) FROM purged_files`).Scan(&seen.row)
	var drives []deletedDrive
	if err == nil {
		drives, err = deletedDrives(request.Context(), api.store.DB(), person.organizationID)
	}
	for _, drive := range drives {
		seen.drives = append(seen.drives, drive.mark())
	}
	var counted storageDeletedWire
	if err == nil {
		counted, err = api.countDeleted(request.Context(), person, seen)
	}
	if err != nil {
		writeBackendError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, counted)
}

// eraseDeleted erases what was seen, but for what is kept, and says how much
// went. Begun, it goes on though the one who asked goes away.
func (api *API) eraseDeleted(response http.ResponseWriter, request *http.Request, person member) {
	var wanted storageEraseWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	seen, err := readSeenDeleted(wanted.UpTo)
	if err != nil {
		writeFailure(response, err)
		return
	}
	defer api.deletingMuch()()
	ctx, now := context.WithoutCancel(request.Context()), time.Now()
	gone, err := api.forget(ctx, now, ofThem, seen.of(person)...)
	if gone.files > 0 {
		api.tellLog(ctx, "ERASE_DELETED_FILES", "FILE_COUNT", strconv.FormatInt(gone.files, 10), "FREED_BYTES", strconv.FormatInt(gone.bytes, 10))
	}
	var drives forgotten
	answer := storageErasedWire{}
	if err == nil {
		drives, answer.KeptDrives, err = api.eraseDrives(ctx, person, seen, now)
	}
	if gone.bytes+drives.bytes > 0 {
		api.letGoSoon()
	}
	answer.Files, answer.Drives, answer.Bytes = gone.files, drives.drives, gone.bytes+drives.bytes
	if err == nil {
		err = api.store.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM purged_files WHERE `+ofThem+` AND `+ofContent, seen.of(person)...).Scan(&answer.KeptFiles)
	}
	if err != nil {
		writeBackendError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, answer)
}

// erasesDeleted words the question for it: how many files and shared drives, how
// much each take, and how many of them stay.
func (asking *asking) erasesDeleted(ctx context.Context, sent sentBody) error {
	upTo, _ := sent.value("upTo").(string)
	seen, err := readSeenDeleted(upTo)
	if err != nil {
		return unjudged(err)
	}
	counted, err := asking.api.countDeleted(ctx, asking.person, seen)
	if err != nil {
		return err
	}
	files, drives := counted.Files-counted.KeptFiles, counted.Drives-counted.KeptDrives
	if files+drives == 0 {
		// Nothing to ask about: the answer is what erasing none of them says.
		return account.AppRefusal{Status: http.StatusOK, Body: storageErasedWire{KeptFiles: counted.KeptFiles, KeptDrives: counted.KeptDrives}}
	}
	asking.title(asking.organization("org.erasesDeleted"), "")
	asking.saysCount(files, sizeSaid(counted.Bytes-counted.KeptBytes), "파일 %d개(%s)를 더는 복원할 수 없습니다.",
		"file (%s) can no longer be restored.", "files (%s) can no longer be restored.")
	asking.saysCount(drives, sizeSaid(counted.DriveBytes-counted.KeptDriveBytes), "공유 드라이브 %d개(%s)와 그 안의 파일을 더는 복원할 수 없습니다.",
		"shared drive (%s) and everything in it can no longer be restored.", "shared drives (%s) and everything in them can no longer be restored.")
	asking.saysCount(counted.KeptFiles, "", "보존 중인 파일 %d개는 남습니다.", "file on hold stays.", "files on hold stay.")
	asking.saysCount(counted.KeptDrives, "", "보존 중인 공유 드라이브 %d개는 남습니다.", "shared drive on hold stays.", "shared drives on hold stay.")
	return nil
}

// saysCount adds a line of how many of something and how much it takes, in the
// question's language, for more than none.
func (asking *asking) saysCount(count int64, size, korean, one, more string) {
	if count == 0 {
		return
	}
	line, said := countwords.Of(int(count), one, more), []any{size}
	if asking.language == delivery.Korean {
		line, said = korean, []any{count, size}
	}
	if size == "" {
		said = said[:len(said)-1]
	}
	asking.more(meant.Plain(fmt.Sprintf(line, said...)))
}

// sizeSaid is an amount as the drive's screens write one (format.ts formatSize).
func sizeSaid(bytes int64) string {
	size, unit := float64(bytes)/1024, 0
	units := []string{"KB", "MB", "GB", "TB"}
	for ; size >= 1024 && unit < len(units)-1; unit++ {
		size /= 1024
	}
	if unit == 0 || size >= 10 {
		return strconv.FormatFloat(size, 'f', 0, 64) + units[unit]
	}
	return strings.TrimSuffix(strconv.FormatFloat(size, 'f', 1, 64), ".0") + units[unit]
}
