package store

import (
	"context"
	"database/sql"
	"fmt"
	"runtime"
	"time"

	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/keptroom"
	"leafen.org/leafen/internal/nothingdone"
)

// DB is the drive's database as its packages use it. What changes it goes
// through the one connection that writes — one writer at a time is SQLite's
// own rule, and one connection keeps the drive's writes from queueing behind
// each other's locks — and what only reads goes through connections of its
// own, so a long list or an export never keeps the others waiting. A read
// outside a transaction sees everything written before it; what a
// transaction has not finished only the transaction sees.
//
// A change the file isn't free for in time, another program or a copy being
// made holding it, fails before it begins, and says so of the request it is
// asked for (nothingdone): the screen asks again where nothing was done before.
type DB struct {
	writes, reads *sql.DB
	path          string
}

// readers is how many reads run at once: a processor each, within reason.
func readers() int {
	return min(max(runtime.GOMAXPROCS(0), 4), 16)
}

// openReads opens the connections that read: they can't change the file, yet
// may keep tables of their own for a moment, as a search does.
func openReads(path string) (*sql.DB, error) {
	reads, err := datafiles.OpenDatabase("file:" + path +
		"?mode=ro&_pragma=busy_timeout(" + fmt.Sprint(busyTimeout.Milliseconds()) + ")")
	if err != nil {
		return nil, err
	}
	reads.SetMaxOpenConns(readers())
	reads.SetMaxIdleConns(readers())
	reads.SetConnMaxIdleTime(5 * time.Minute)
	return reads, nil
}

// QueryContext reads rows.
func (db *DB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return db.reads.QueryContext(ctx, query, args...)
}

// QueryRowContext reads one row.
func (db *DB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return db.reads.QueryRowContext(ctx, query, args...)
}

// ExecContext makes a change of one statement.
func (db *DB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	result, err := db.writes.ExecContext(ctx, query, args...)
	return result, changed(ctx, err)
}

// ChangeRowContext makes a change of one statement that answers a row (RETURNING).
func (db *DB) ChangeRowContext(ctx context.Context, query string, args ...any) ChangedRow {
	return ChangedRow{ctx, db.writes.QueryRowContext(ctx, query, args...)}
}

// ChangedRow is the row a change answers.
type ChangedRow struct {
	ctx context.Context
	row *sql.Row
}

// Scan reads it, as a row's own does: sql.ErrNoRows where nothing was changed.
func (one ChangedRow) Scan(into ...any) error {
	return changed(one.ctx, one.row.Scan(into...))
}

// BeginTx starts a change of several statements; what it reads, it reads as it goes.
func (db *DB) BeginTx(ctx context.Context, options *sql.TxOptions) (*sql.Tx, error) {
	tx, err := db.writes.BeginTx(ctx, options)
	return tx, changed(ctx, err)
}

// changed notes a change made, or begun, as done by whose request it is, and
// says of one the file wasn't free for whose it was. One begun may come to
// nothing yet: then nothing is said of the request, as before.
func changed(ctx context.Context, err error) error {
	if err == nil {
		nothingdone.Did(ctx)
	}
	return nothingdone.Held(ctx, err, false)
}

// EmptyLog has the file's log give the disk back what its changes took, once
// nobody reads it, which it waits for only a moment.
func (db *DB) EmptyLog(ctx context.Context) {
	for range 5 {
		// One it can't empty is only so much less room.
		if emptied, _ := keptroom.EmptyLog(ctx, db.path); emptied {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// Writes is the connection that writes, for what the server's shared parts
// keep in the drive's file, which write for themselves; Reads, for what they
// only read there.
func (db *DB) Writes() *sql.DB { return db.writes }

// Reads is the connections that read.
func (db *DB) Reads() *sql.DB { return db.reads }
