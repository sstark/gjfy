package cmd

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"bou.ke/monkey"
	"github.com/sstark/gjfy/fileio"
	"github.com/sstark/gjfy/httpio"
	"github.com/sstark/gjfy/store"
	"github.com/sstark/gjfy/tokendb"
)

var mockNow = time.Date(2009, time.November, 10, 23, 0, 0, 0, time.UTC)

func createAuthDBFile(dir, content string) {
	authDBFile, _ := os.Create(filepath.Join(dir, tokendb.AuthFileName))
	defer authDBFile.Close()
	authDBFile.WriteString(content)
}

func createUserMessageViewFile(dir, content string) {
	umvFile, _ := os.Create(filepath.Join(dir, fileio.UserMessageViewFilename))
	defer umvFile.Close()
	umvFile.WriteString(content)
}

func TestUpdateFiles(t *testing.T) {
	tmpdir, _ := os.MkdirTemp("", "gjfy_test")
	os.Chdir(tmpdir)
	createAuthDBFile(tmpdir, `[{
        "token": "test",
        "email": "test@example.org"
    },
    {
        "token": "test2",
        "email": "other@example.org"
    }
]`)
	a1 := updateFiles()
	time.Sleep(time.Millisecond * 2)
	a2 := updateFiles()
	if !reflect.DeepEqual(a1.Auth, a2.Auth) || !reflect.DeepEqual(a1.Css, a2.Css) || !reflect.DeepEqual(a1.Logo, a2.Logo) || a1.UserMessageView != a2.UserMessageView {
		t.Errorf("Running updateFiles twice gives differing results")
	}
	if a1.Updated.Equal(a2.Updated) {
		t.Errorf("Timestamp did not change between updates")
	}
	createAuthDBFile(tmpdir, `[{
        "token": "test",
        "email": "test@example.org"
    },
    {
        "token": "test3",
        "email": "foobar@example.org"
    }
]`)
	if reflect.DeepEqual(a2.Auth, updateFiles().Auth) {
		t.Errorf("auth.db was not updated after changing file")
	}
	userMessage := "foo bar baz!"
	createUserMessageViewFile(tmpdir, userMessage)
	if updateFiles().UserMessageView != userMessage {
		t.Errorf("userMessageView was not updated from file")
	}
}

// Try posting a secret without proper token, then update the auth.db
// file with the correct token, reload it and make sure posting works.
func TestAuthDBUpdatedAtRuntime(t *testing.T) {
	tmpdir, _ := os.MkdirTemp("", "gjfy_test")
	os.Chdir(tmpdir)
	createAuthDBFile(tmpdir, `[{
        "token": "test",
        "email": "test@example.org"
    }
]`)
	assets := httpio.NewAssetStore(updateFiles())
	monkey.Patch(time.Now, func() time.Time {
		return mockNow
	})
	defer monkey.Unpatch(time.Now)
	store := store.New()
	urlbase := "http://localhost:9154"
	postdata := bytes.NewReader([]byte(`{
					"auth_token": "sometoken",
					"secret": "sekrit",
					"max_clicks": 3 
				}`))
	req, _ := http.NewRequest("POST", urlbase+httpio.ApiNew, postdata)
	rr := httptest.NewRecorder()
	handler := httpio.HandleApiNew(store, urlbase, assets)
	handler.ServeHTTP(rr, req)
	if status := rr.Code; status != http.StatusUnauthorized {
		t.Errorf("handler returned wrong status code: got %v, wanted %v", status, http.StatusUnauthorized)
	}
	expected := `{"error":"unauthorized"}
`
	if rr.Body.String() != expected {
		t.Errorf("handler returned unexpected body: got\n%v want\n%v",
			rr.Body.String(), expected)
	}
	createAuthDBFile(tmpdir, `[{
        "token": "test",
        "email": "test@example.org"
    },
    {
        "token": "sometoken",
        "email": "other@example.org"
    }
]`)
	assets.Store(updateFiles())
	postdata2 := bytes.NewReader([]byte(`{
					"auth_token": "sometoken",
					"secret": "sekrit",
					"max_clicks": 3 
				}`))
	req2, _ := http.NewRequest("POST", urlbase+httpio.ApiNew, postdata2)
	rr2 := httptest.NewRecorder()
	handler.ServeHTTP(rr2, req2)
	if status := rr2.Code; status != http.StatusCreated {
		t.Errorf("handler returned wrong status code: got %v, wanted %v", status, http.StatusCreated)
	}
	expected2 := `{"secret":"#HIDDEN#","max_clicks":3,"clicks":0,"date_added":"2009-11-10T23:00:00Z","valid_for":7,"auth_token":"other@example.org","id":"5SxjhlIQghCDo4pVktIqVKsti1TGqJ5O9g6eEJMTyhA","path_query":"/g?id=5SxjhlIQghCDo4pVktIqVKsti1TGqJ5O9g6eEJMTyhA","url":"http://localhost:9154/g?id=5SxjhlIQghCDo4pVktIqVKsti1TGqJ5O9g6eEJMTyhA","api_url":"http://localhost:9154/api/v1/get/5SxjhlIQghCDo4pVktIqVKsti1TGqJ5O9g6eEJMTyhA"}
`
	if rr2.Body.String() != expected2 {
		t.Errorf("handler returned unexpected body: got\n%v want\n%v", rr2.Body.String(), expected2)
	}
}

// Reloading assets while requests are served must be free of data races
// (run with -race), and requests must see the reloaded auth.db.
func TestReloadAssetsConcurrent(t *testing.T) {
	tmpdir := t.TempDir()
	t.Chdir(tmpdir)
	createAuthDBFile(tmpdir, `[{"token": "oldtoken", "email": "test@example.org"}]`)
	assets := httpio.NewAssetStore(updateFiles())
	sig := make(chan os.Signal)
	defer close(sig)
	go reloadAssets(sig, assets)

	memstore := store.New()
	memstore.NewEntry("secret", 1000000, 1, "", "id")
	urlbase := "http://localhost:9154"
	handlers := map[string]http.Handler{
		httpio.ApiNew: httpio.HandleApiNew(memstore, urlbase, assets),
		httpio.Get:    httpio.HandleGet(memstore, urlbase, false, assets),
		httpio.Css:    httpio.HandleStaticCss(assets),
		httpio.Logo:   httpio.HandleStaticLogo(assets),
	}
	request := func(path, token string) int {
		var req *http.Request
		if path == httpio.ApiNew {
			req = httptest.NewRequest("POST", path, strings.NewReader(`{"auth_token":"`+token+`","secret":"s"}`))
		} else {
			req = httptest.NewRequest("GET", path+"?id=id", nil)
		}
		rr := httptest.NewRecorder()
		handlers[path].ServeHTTP(rr, req)
		return rr.Code
	}

	var wg sync.WaitGroup
	for path := range handlers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				request(path, "oldtoken")
			}
		}()
	}
	for i := 0; i < 20; i++ {
		sig <- syscall.SIGHUP
	}
	wg.Wait()

	createAuthDBFile(tmpdir, `[{"token": "newtoken", "email": "test@example.org"}]`)
	sig <- syscall.SIGHUP
	deadline := time.Now().Add(2 * time.Second)
	for request(httpio.ApiNew, "newtoken") != http.StatusCreated {
		if time.Now().After(deadline) {
			t.Fatal("new token not accepted after reload")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if status := request(httpio.ApiNew, "oldtoken"); status != http.StatusUnauthorized {
		t.Errorf("old token after reload: got status %v, wanted %v", status, http.StatusUnauthorized)
	}
}
