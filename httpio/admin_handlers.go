package httpio

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/sstark/gjfy/store"
)

var (
	maxDump int64 = 64 << 20 // 64MB
)

// ImportResult is the reply to an import request.
type ImportResult struct {
	Added   int `json:"added"`
	Skipped int `json:"skipped"`
}

// AdminMux returns the handlers for the admin socket. They must never be
// served on a network listener: export hands out every secret.
func AdminMux(memstore *store.SecretStore, urlbase string) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle(AdminNew, HandleAdminNew(memstore, urlbase))
	mux.Handle(AdminExport, HandleAdminExport(memstore))
	mux.Handle(AdminImport, HandleAdminImport(memstore))
	return mux
}

// HandleAdminExport replies with all secrets. This does not count as a
// click and sends no notifications.
func HandleAdminExport(memstore *store.SecretStore) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			jsonRespond(w, http.StatusMethodNotAllowed, jsonError{"method not allowed"})
			return
		}
		dump := memstore.Export()
		log.Printf("exported %d secrets via admin socket", len(dump.Secrets))
		jsonRespond(w, http.StatusOK, dump)
	})
}

// HandleAdminImport adds the secrets of an exported dump to the store.
func HandleAdminImport(memstore *store.SecretStore) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			jsonRespond(w, http.StatusMethodNotAllowed, jsonError{"method not allowed"})
			return
		}
		var dump store.Dump
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxDump)).Decode(&dump); err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				jsonRespond(w, http.StatusRequestEntityTooLarge, jsonError{"dump too large"})
			} else {
				jsonRespond(w, http.StatusUnprocessableEntity, jsonError{err.Error()})
			}
			return
		}
		added, skipped, err := memstore.Import(dump)
		if err != nil {
			jsonRespond(w, http.StatusUnprocessableEntity, jsonError{err.Error()})
			return
		}
		log.Printf("imported %d secrets via admin socket, skipped %d", added, skipped)
		jsonRespond(w, http.StatusOK, ImportResult{added, skipped})
	})
}
