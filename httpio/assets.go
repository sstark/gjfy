package httpio

import (
	"sync/atomic"
	"time"

	"github.com/sstark/gjfy/tokendb"
)

// Assets are the files that can be changed while gjfy runs. They are
// reloaded together on SIGHUP.
type Assets struct {
	Auth            tokendb.TokenDB
	Css             []byte
	Logo            []byte
	UserMessageView string
	Updated         time.Time
}

// AssetStore holds the current Assets. It is safe for concurrent use: a
// reload replaces all of them at once, so handlers always see a consistent
// set.
type AssetStore struct {
	current atomic.Pointer[Assets]
}

// NewAssetStore returns an AssetStore holding a.
func NewAssetStore(a *Assets) *AssetStore {
	s := &AssetStore{}
	s.Store(a)
	return s
}

// Load returns the current assets. They must not be modified.
func (s *AssetStore) Load() *Assets {
	return s.current.Load()
}

// Store replaces the current assets with a.
func (s *AssetStore) Store(a *Assets) {
	s.current.Store(a)
}
