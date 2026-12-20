package httpio

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sstark/gjfy/store"
)

func TestHandleAdminNew(t *testing.T) {
	tests := map[string]struct {
		body  string
		owner string
	}{
		"without email": {`{"secret":"hunter2","max_clicks":2,"valid_for":3}`, ""},
		"with email":    {`{"secret":"hunter2","max_clicks":2,"valid_for":3,"email":"a@example.org"}`, "a@example.org"},
	}
	for label, test := range tests {
		t.Run(label, func(t *testing.T) {
			st := store.New()
			rr := httptest.NewRecorder()
			HandleAdminNew(st, "http://localhost:9154").ServeHTTP(rr, httptest.NewRequest("POST", AdminNew, strings.NewReader(test.body)))
			if rr.Code != http.StatusCreated {
				t.Fatalf("got status %v, wanted %v: %s", rr.Code, http.StatusCreated, rr.Body)
			}
			var info store.StoreEntryInfo
			json.Unmarshal(rr.Body.Bytes(), &info)
			if info.Secret != "#HIDDEN#" || !strings.HasPrefix(info.Url, "http://localhost:9154/g?id=") {
				t.Errorf("unexpected reply %s", rr.Body)
			}
			e, ok := st.GetEntry(info.Id)
			if !ok || e.Secret != "hunter2" || e.MaxClicks != 2 || e.ValidFor != 3 || e.AuthToken != test.owner {
				t.Errorf("unexpected entry %v, %v", e, ok)
			}
		})
	}
}

func TestHandleAdminNewRejects(t *testing.T) {
	tests := map[string]struct {
		method, body string
		status       int
	}{
		"GET":                  {"GET", "", http.StatusMethodNotAllowed},
		"auth_token not taken": {"POST", `{"secret":"s","auth_token":"x"}`, http.StatusUnprocessableEntity},
		"clicks set by client": {"POST", `{"secret":"s","clicks":-5}`, http.StatusUnprocessableEntity},
		"empty secret":         {"POST", `{"secret":""}`, http.StatusUnprocessableEntity},
		"valid_for too large":  {"POST", `{"secret":"s","valid_for":400}`, http.StatusUnprocessableEntity},
		"email with name":      {"POST", `{"secret":"s","email":"Joe <a@example.org>"}`, http.StatusUnprocessableEntity},
		"email like option":    {"POST", `{"secret":"s","email":"-oX@example.org"}`, http.StatusUnprocessableEntity},
		"not an email":         {"POST", `{"secret":"s","email":"root"}`, http.StatusUnprocessableEntity},
	}
	for label, test := range tests {
		t.Run(label, func(t *testing.T) {
			st := store.New()
			rr := httptest.NewRecorder()
			HandleAdminNew(st, "").ServeHTTP(rr, httptest.NewRequest(test.method, AdminNew, strings.NewReader(test.body)))
			if rr.Code != test.status {
				t.Errorf("got status %v, wanted %v: %s", rr.Code, test.status, rr.Body)
			}
			if len(st.Export().Secrets) != 0 {
				t.Errorf("secret was stored despite error")
			}
		})
	}
}
