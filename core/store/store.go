// Package store is a profile's database, store.db in its folder: SQLite, in which each
// feature keeps its own tables (docs/store.md). One worker runs every read and write, in the
// order asked, each a transaction of its own, so the main thread never waits on the database
// and a read sees every write asked before it.
package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"projectb/timeline"
)

// Store is one profile's database and its worker.
type Store struct {
	db   *sql.DB
	jobs chan func()
	done chan struct{}
	// closed says Close has been called: a job asked for after it is not run. The lock is
	// held to ask and to close, as a send on a closed channel stops the app.
	mu     sync.RWMutex
	closed bool
}

// ErrClosed is Wait's answer for a job asked for after Close.
var ErrClosed = errors.New("the store is closed")

// Tx is a job's transaction.
type Tx = sql.Tx

// Open opens dir/store.db, making it when it isn't there, and starts its worker. A store.db
// SQLite can't open as a database, damaged or not one at all, goes aside with its WAL as
// store.db.backup-<when>, and a new one is made in its place: the features' first steps then
// read their old files again, when the profile still has them.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "store.db")
	db, err := openDB(path)
	if damaged(err) {
		backup := path + ".backup-" + time.Now().UTC().Format("20060102T150405Z")
		for _, suffix := range []string{"", "-wal", "-shm"} {
			if err := os.Rename(path+suffix, backup+suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
		}
		timeline.Errorf("store: %s is not a database SQLite can open (%v): moved to %s, and a new one made", path, err, backup)
		db, err = openDB(path)
	}
	if err != nil {
		return nil, fmt.Errorf("store: %s: %w", path, err)
	}
	s := &Store{db: db, jobs: make(chan func(), 4096), done: make(chan struct{})}
	go s.work()
	return s, nil
}

// openDB opens the database at path, with the store's own table.
func openDB(path string) (*sql.DB, error) {
	db, err := openSQLite(path)
	if err != nil {
		return nil, err
	}
	// One connection, the worker's: nothing else reads or writes.
	db.SetMaxOpenConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema (feature TEXT PRIMARY KEY, step INTEGER NOT NULL) WITHOUT ROWID`); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// Do runs job on the worker, in a transaction that commits when it returns nil and rolls back
// when it returns an error, which goes to the timeline. A job's answer goes back to the main
// thread by whatever the feature posts it with.
func (s *Store) Do(job func(*Tx) error) {
	s.ask(func() { s.run(job) })
}

// ask hands the worker a job, and says whether it took it: not once the store is closed, as
// the app ends, when a goroutine or a timer of a feature's may still ask.
func (s *Store) ask(job func()) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return false
	}
	s.jobs <- job
	return true
}

// Watch, when set, is called by each Wait on the goroutine that waits, before it does:
// core/perf counts the waits made on the main thread. Never set in the app.
var Watch func()

// Wait is Do, and returns once the job has run, with its error. Only for what is small and
// needed at start: the main thread waits meanwhile.
func (s *Store) Wait(job func(*Tx) error) error {
	if Watch != nil {
		Watch()
	}
	got := make(chan error, 1)
	if !s.ask(func() { got <- s.run(job) }) {
		return ErrClosed
	}
	return <-got
}

// Schema brings a feature's tables up to date, on the worker, before any job asked after
// it: the steps the profile has not had run in order, in one transaction that ends by
// keeping the number of the last. A step, once released, never changes; a change is a step
// added at the end.
func (s *Store) Schema(feature string, steps ...func(*Tx) error) {
	s.Do(func(tx *Tx) error {
		had := 0
		err := tx.QueryRow(`SELECT step FROM schema WHERE feature = ?`, feature).Scan(&had)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if had >= len(steps) {
			return nil
		}
		for i := had; i < len(steps); i++ {
			if err := steps[i](tx); err != nil {
				return fmt.Errorf("%s, step %d: %w", feature, i+1, err)
			}
		}
		_, err = tx.Exec(`INSERT INTO schema (feature, step) VALUES (?, ?) ON CONFLICT (feature) DO UPDATE SET step = excluded.step`, feature, len(steps))
		if err == nil {
			timeline.Infof("store: %s from step %d to %d", feature, had, len(steps))
		}
		return err
	})
}

// Close runs the jobs already asked for, then closes the database.
func (s *Store) Close() {
	s.mu.Lock()
	s.closed = true
	close(s.jobs)
	s.mu.Unlock()
	<-s.done
	if err := s.db.Close(); err != nil {
		timeline.Errorf("store: %v", err)
	}
}

func (s *Store) work() {
	defer close(s.done)
	for job := range s.jobs {
		job()
	}
}

func (s *Store) run(job func(*Tx) error) error {
	tx, err := s.db.Begin()
	if err == nil {
		if err = job(tx); err == nil {
			err = tx.Commit()
		} else {
			tx.Rollback()
		}
	}
	if err != nil {
		timeline.Errorf("store: %v", err)
	}
	return err
}

// NewID is a UUIDv7 as text: the time in milliseconds, then random bits, so an id made later
// sorts later. Every row that may sync one day has one, made once.
func NewID() string {
	var b [16]byte
	rand.Read(b[:])
	ms := time.Now().UnixMilli()
	for i := range 6 {
		b[i] = byte(ms >> (40 - 8*i))
	}
	b[6] = b[6]&0x0f | 0x70
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// Now is the time a row was edited: Unix milliseconds.
func Now() int64 { return time.Now().UnixMilli() }
