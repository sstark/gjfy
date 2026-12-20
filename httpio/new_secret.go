package httpio

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/sstark/gjfy/store"
)

const (
	maxValidFor = 365 // days
)

// NewSecret holds the fields a client may set when creating a secret.
// Zero values mean the defaults of the store.
type NewSecret struct {
	Secret    string `json:"secret"`
	MaxClicks int    `json:"max_clicks"`
	ValidFor  int    `json:"valid_for"`
}

func (n NewSecret) validate() error {
	switch {
	case n.Secret == "":
		return errors.New("secret must not be empty")
	case n.MaxClicks < 0:
		return errors.New("max_clicks must be positive")
	case n.ValidFor < 0 || n.ValidFor > maxValidFor:
		return fmt.Errorf("valid_for must be between 1 and %d days", maxValidFor)
	}
	return nil
}

// entry returns a store entry for the new secret, owned by owner.
func (n NewSecret) entry(owner string) store.StoreEntry {
	return store.StoreEntry{Secret: n.Secret, MaxClicks: n.MaxClicks, ValidFor: n.ValidFor, AuthToken: owner}
}

// decodeStrict decodes a json request into v, rejecting unknown fields, and
// validates it.
func decodeStrict(body []byte, v interface{ validate() error }) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	return v.validate()
}
