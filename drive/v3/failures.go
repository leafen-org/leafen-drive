package v3

import (
	"context"
	"errors"
	"log"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"

	"leafen.org/leafen/internal/keptroom"
	"leafen.org/leafen/internal/nothingdone"
)

// errNoStoredFiles is a server whose drive was given nowhere to keep its files' content.
var errNoStoredFiles = errors.New("nowhere to keep stored files")

// noteFailure tells the server's log why the drive couldn't do what was
// asked, and where in it, beside the request log's line of the answer: a
// change refused for a moment's reason — its file busy, the disk full — left
// nothing to find it by. A request whose person went away before its answer
// is no failure.
func noteFailure(err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	// The place that answered is the first that isn't one of the ways to answer so.
	places := make([]uintptr, 4)
	frames := runtime.CallersFrames(places[:runtime.Callers(2, places)])
	frame, more := frames.Next()
	for more && (strings.HasSuffix(frame.Function, ".writeBackendError") || strings.HasSuffix(frame.Function, ".writeFailure")) {
		frame, more = frames.Next()
	}
	log.Printf("drive: a request couldn't be answered (%s:%d): %v", filepath.Base(frame.File), frame.Line, err)
}

// writeBackendError answers what the drive couldn't do now. The answer says
// nothing of why, as it is anyone's to read; the server's log does
// (failures.go). But for a disk with no room, which trying again doesn't
// mend: that is said as it is of an upload; and for a change the drive's file
// wasn't free for, nothing of whose request was done: that may be asked again
// (nothingdone).
func writeBackendError(response http.ResponseWriter, err error) {
	noteFailure(err)
	if keptroom.Full(err) {
		serverFull().answer(response, http.StatusForbidden)
		return
	}
	writeError(response, nothingdone.Status(response.Header(), err), "backendError", "Backend Error")
}
