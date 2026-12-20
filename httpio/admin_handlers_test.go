package httpio

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sstark/gjfy/store"
)

func TestHandleAdminExport(t *testing.T) {
	st := store.New()
	st.NewEntry("secret", 1, 1, "auth", "id")
	rr := httptest.NewRecorder()
	HandleAdminExport(st).ServeHTTP(rr, httptest.NewRequest("GET", AdminExport, nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("got status %v, wanted %v", rr.Code, http.StatusOK)
	}
	var dump store.Dump
	if err := json.Unmarshal(rr.Body.Bytes(), &dump); err != nil {
		t.Fatal(err)
	}
	if dump.Version != store.DumpVersion || dump.Secrets["id"].Secret != "secret" {
		t.Errorf("unexpected dump: %v", dump)
	}
	// exporting is not a click
	if e, ok := st.GetEntry("id"); !ok || e.Clicks != 0 {
		t.Errorf("export changed the entry: %v, %v", e, ok)
	}
}

func TestHandleAdminImport(t *testing.T) {
	src := store.New()
	src.NewEntry("secret", 1, 1, "auth", "id")
	body, _ := json.Marshal(src.Export())
	dst := store.New()
	rr := httptest.NewRecorder()
	HandleAdminImport(dst).ServeHTTP(rr, httptest.NewRequest("POST", AdminImport, strings.NewReader(string(body))))
	if rr.Code != http.StatusOK {
		t.Fatalf("got status %v, wanted %v: %s", rr.Code, http.StatusOK, rr.Body)
	}
	if want := `{"added":1,"skipped":0}` + "\n"; rr.Body.String() != want {
		t.Errorf("got %q, wanted %q", rr.Body.String(), want)
	}
	if e, ok := dst.GetEntry("id"); !ok || e.Secret != "secret" {
		t.Errorf("secret not imported")
	}
}

func TestHandleAdminErrors(t *testing.T) {
	defer func(old int64) { maxDump = old }(maxDump)
	maxDump = 100
	tests := map[string]struct {
		handler func(*store.SecretStore) http.Handler
		method  string
		body    string
		status  int
	}{
		"export with POST": {HandleAdminExport, "POST", "", http.StatusMethodNotAllowed},
		"import with GET":  {HandleAdminImport, "GET", "", http.StatusMethodNotAllowed},
		"malformed json":   {HandleAdminImport, "POST", `{"version":`, http.StatusUnprocessableEntity},
		"wrong version":    {HandleAdminImport, "POST", `{"version":99,"secrets":{}}`, http.StatusUnprocessableEntity},
		"dump too large":   {HandleAdminImport, "POST", `{"version":1,"secrets":{"id":{"secret":"` + strings.Repeat("x", 200) + `"}}}`, http.StatusRequestEntityTooLarge},
	}
	for label, test := range tests {
		t.Run(label, func(t *testing.T) {
			st := store.New()
			rr := httptest.NewRecorder()
			test.handler(st).ServeHTTP(rr, httptest.NewRequest(test.method, "/", strings.NewReader(test.body)))
			if rr.Code != test.status {
				t.Errorf("got status %v, wanted %v: %s", rr.Code, test.status, rr.Body)
			}
			if len(st.Export().Secrets) != 0 {
				t.Errorf("store changed on error")
			}
		})
	}
}

func TestAdminMux(t *testing.T) {
	mux := AdminMux(store.New(), "http://localhost:9154")
	for path, status := range map[string]int{AdminExport: http.StatusOK, ApiNew: http.StatusNotFound, "/": http.StatusNotFound} {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest("GET", path, nil))
		if rr.Code != status {
			t.Errorf("%s: got status %v, wanted %v", path, rr.Code, status)
		}
	}
}
