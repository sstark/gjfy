package tokendb

import (
	"bytes"
	"log"
	"os"
	"sync"

	"github.com/sstark/gjfy/store"
)

// File is an auth token database on disk. It is read again whenever its
// content has changed, so edits take effect without restarting or
// signalling gjfy. If the changed file is invalid, the previous tokens are
// kept.
type File struct {
	// find returns the path of the file, or "" if there is none
	find func() string

	mu      sync.Mutex
	read    bool   // whether the file was read at all
	path    string // of the file last read
	content []byte // of the file last read
	readErr string // error reading the file last time
	db      TokenDB
}

// NewFile reads the auth token database found by find.
func NewFile(find func() string) *File {
	f := &File{find: find}
	f.Reload()
	return f
}

// Reload reads the file again, even if it seems unchanged.
func (f *File) Reload() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.update(true)
}

// IsAuthorized works like TokenDB.IsAuthorized, after reading the file
// again if it has changed.
func (f *File) IsAuthorized(entry *store.StoreEntry) bool {
	f.mu.Lock()
	f.update(false)
	db := f.db
	f.mu.Unlock()
	return db.IsAuthorized(entry)
}

// Tokens returns the tokens currently in use. They must not be modified.
func (f *File) Tokens() TokenDB {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.db
}

// update reads the file and uses its tokens if its content has changed, or
// if force is set. The content is compared instead of the modification
// time, as two quick changes of the same size can have the same time. The
// caller must hold f.mu.
func (f *File) update(force bool) {
	path := f.find()
	var content []byte
	var err error
	if path != "" {
		content, err = os.ReadFile(path)
	}
	readErr := ""
	if err != nil {
		readErr = err.Error()
	}
	if !force && f.read && path == f.path && readErr == f.readErr && bytes.Equal(content, f.content) {
		return
	}
	// Remember the file even if it is invalid, so it is only parsed again
	// after the next change.
	f.read, f.path, f.content, f.readErr = true, path, content, readErr
	if path == "" {
		log.Printf("could not find %s, no auth tokens", AuthFileName)
		f.db = nil
		return
	}
	var db TokenDB
	if err == nil {
		db, err = ParseTokenDB(content)
	}
	if err != nil {
		if f.db != nil {
			log.Printf("error reading %s, keeping the %d previous auth tokens: %s", path, len(f.db), err)
		} else {
			log.Printf("error reading %s, no auth tokens: %s", path, err)
		}
		return
	}
	f.db = db
	log.Printf("found %d auth tokens in %s", len(db), path)
}
