package v3

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"slices"
	"sync"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// BringStands says how a file or a folder shared by a link stands now
// (bringin.Standing). It finds what would go anew, by the same rules as
// BringPack does, without opening a file: whose access is limited, whose
// owner keeps it from being taken or that is in the trash is out of it at
// once, however that came to be. No drive item is Public: what the web sees of
// a published office file is another copy (takesOnly).
func (api *API) BringStands(ctx context.Context, by account.Identity, thing bringin.Thing) (bringin.Standing, error) {
	person, err := api.bringerAlone(ctx, by)
	if err != nil {
		return bringin.Standing{}, err
	}
	author, err := api.authorWord(ctx, person.UserID)
	if err != nil {
		return bringin.Standing{}, err
	}
	tree, _, err := api.takenNow(ctx, person, thing, false)
	if err != nil {
		return bringin.Standing{}, err
	}
	reach := tree.reach(&api.unmade)
	return bringin.Standing{Reach: reach, Mark: tree.mark(reach, author)}, nil
}

// reach changes as less goes: which items do, and the versions of them that
// someone deleted, whose content a file packed before may hold.
func (tree *takenTree) reach(unmade *versionsUnmade) string {
	ids := make([]string, 0, len(tree.items))
	for _, item := range tree.items {
		ids = append(ids, item.id)
	}
	slices.Sort(ids)
	return digested(func(into hash.Hash) {
		unmade.write(into, ids)
	})
}

// mark changes as anything BringPack reads does.
func (tree *takenTree) mark(reach, author string) string {
	return digested(func(into hash.Hash) {
		hashWords(into, reach, author)
		hashNumber(into, bringVersion)
		for _, item := range tree.items {
			hashNumber(into, int64(item.In))
			hashWords(into, item.Name, item.mimeType, item.blob)
		}
	})
}

func digested(write func(hash.Hash)) string {
	sum := sha256.New()
	write(sum)
	return hex.EncodeToString(sum.Sum(nil))
}

func hashNumber(into hash.Hash, number int64) { _ = binary.Write(into, binary.BigEndian, number) }

func hashWords(into hash.Hash, words ...string) {
	for _, word := range words {
		hashNumber(into, int64(len(word)))
		into.Write([]byte(word))
	}
}

// versionsUnmade is how many versions people deleted of each file since the
// drive began. The one before a deleted current version takes its place, so a
// file changed again stands as if none had been deleted, and nothing the drive
// keeps says one was: this does, and begun, new each time the drive begins,
// says that what it counted before is no longer known.
type versionsUnmade struct {
	sync.Mutex
	begun string
	files map[string]int64
}

func (unmade *versionsUnmade) add(fileID string) {
	unmade.Lock()
	defer unmade.Unlock()
	if unmade.files == nil {
		unmade.files = map[string]int64{}
	}
	unmade.files[fileID]++
}

func (unmade *versionsUnmade) write(into hash.Hash, ids []string) {
	unmade.Lock()
	defer unmade.Unlock()
	if unmade.begun == "" {
		begun := make([]byte, 16)
		_, _ = rand.Read(begun)
		unmade.begun = base64.RawURLEncoding.EncodeToString(begun)
	}
	hashWords(into, unmade.begun)
	for _, id := range ids {
		hashWords(into, id)
		hashNumber(into, unmade.files[id])
	}
}
