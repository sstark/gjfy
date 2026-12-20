package httpio

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"path"

	"github.com/sstark/gjfy/store"
)

const (
	maxData = 1048576 // 1MB
)

type jsonError struct {
	Error string `json:"error"`
}

func HandleApiGet(memstore *store.SecretStore, urlbase string, fNotify bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := path.Base(r.URL.Path)
		if entry, ok := memstore.Click(id, r, fNotify); !ok {
			log.Printf("entry not found: %s", id)
			jsonRespond(w, http.StatusNotFound, jsonError{"not found"})
		} else {
			jsonRespond(w, http.StatusOK, store.MakeEntryInfo(entry, id, urlbase, Get, ApiGet))
		}
	})
}

// Authorizer decides whether the auth token in entry may create secrets. It
// replaces the token by the email address of its owner.
type Authorizer interface {
	IsAuthorized(entry *store.StoreEntry) bool
}

// apiNewRequest is the request to create a new secret via the public API.
type apiNewRequest struct {
	NewSecret
	AuthToken string `json:"auth_token"`
}

func HandleApiNew(memstore *store.SecretStore, urlbase string, auth Authorizer) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req apiNewRequest

		body, err := io.ReadAll(io.LimitReader(r.Body, maxData))
		if err != nil {
			panic(err)
		}
		if err := r.Body.Close(); err != nil {
			panic(err)
		}
		if err := decodeStrict(body, &req); err != nil {
			log.Printf("error processing json: %s", err)
			jsonRespond(w, http.StatusUnprocessableEntity, jsonError{err.Error()})
			return
		}
		entry := req.entry(req.AuthToken)
		if !auth.IsAuthorized(&entry) {
			log.Printf("unauthorized when trying to make new entry")
			jsonRespond(w, http.StatusUnauthorized, jsonError{"unauthorized"})
			return
		}
		id := memstore.AddEntry(entry, "")
		newEntry, _ := memstore.GetEntryInfoHidden(id, urlbase, Get, ApiGet)
		log.Println("New ID:", id)
		jsonRespond(w, http.StatusCreated, newEntry)
	})
}

func jsonRespond(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	w.WriteHeader(status)
	if jerr := json.NewEncoder(w).Encode(data); jerr != nil {
		log.Printf("error encoding json: %s", jerr)
		_, err := w.Write([]byte(`{"error":"internal error"}`))
		if err != nil {
			log.Printf("error writing response: %s", err)
		}
	}
}
