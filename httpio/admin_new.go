package httpio

import (
	"io"
	"log"
	"net/http"

	"github.com/sstark/gjfy/misc"
	"github.com/sstark/gjfy/store"
)

// AdminNewRequest is the request to create a secret via the admin socket.
type AdminNewRequest struct {
	NewSecret
	// Email receives click notifications. Optional.
	Email string `json:"email,omitempty"`
}

func (a AdminNewRequest) validate() error {
	if err := a.NewSecret.validate(); err != nil {
		return err
	}
	if a.Email == "" {
		return nil
	}
	return misc.CheckEmail(a.Email)
}

// HandleAdminNew creates a secret without an auth token. Access to the
// admin socket is the authorization.
func HandleAdminNew(memstore *store.SecretStore, urlbase string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			jsonRespond(w, http.StatusMethodNotAllowed, jsonError{"method not allowed"})
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, maxData))
		if err != nil {
			jsonRespond(w, http.StatusBadRequest, jsonError{err.Error()})
			return
		}
		var req AdminNewRequest
		if err := decodeStrict(body, &req); err != nil {
			jsonRespond(w, http.StatusUnprocessableEntity, jsonError{err.Error()})
			return
		}
		id := memstore.AddEntry(req.entry(req.Email), "")
		log.Println("New ID via admin socket:", id)
		newEntry, _ := memstore.GetEntryInfoHidden(id, urlbase, Get, ApiGet)
		jsonRespond(w, http.StatusCreated, newEntry)
	})
}
