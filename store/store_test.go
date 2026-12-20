package store

import (
	"fmt"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
	"time"

	"bou.ke/monkey"
)

var mockNow = time.Date(2009, time.November, 10, 23, 0, 0, 0, time.UTC)

func TestHashStruct(t *testing.T) {
	var in = StoreEntry{"secret1", 5, 0, mockNow, 3, "authtoken"}
	var wanted = "0Y3Mkcz36xM0hwrSnVw3PMebEMfa27Oi1mmuaELD4-Q"
	got := hashStruct(in)
	if got != wanted {
		t.Errorf("got %v, wanted %v", got, wanted)
	}
}

type StoreEntryInput struct {
	secret    string
	maxClicks int
	validFor  int
	authToken string
	id        string
}

type StoreEntryOutput struct {
	StoreEntry
	id string
}

type StoreEntryTestPair struct {
	in  StoreEntryInput
	out StoreEntryOutput
}

var StoreEntryTestPairs = []StoreEntryTestPair{
	{
		StoreEntryInput{"secret1", 5, 3, "authtoken", "id1"},
		StoreEntryOutput{StoreEntry{"secret1", 5, 0, mockNow, 3, "authtoken"}, "id1"},
	},
	{
		StoreEntryInput{"secret2", 2, 3, "authtoken", ""},
		StoreEntryOutput{StoreEntry{"secret2", 2, 0, mockNow, 3, "authtoken"}, "iLbLBYFzULLUfB84p8VHldWd4VnHg0mZq_5S45p0lEk"},
	},
}

func TestStore_NewEntry(t *testing.T) {
	monkey.Patch(time.Now, func() time.Time {
		return mockNow
	})
	defer monkey.Unpatch(time.Now)
	store := New()
	for _, p := range StoreEntryTestPairs {
		outId := store.NewEntry(p.in.secret, p.in.maxClicks, p.in.validFor, p.in.authToken, p.in.id)
		if outId != p.out.id {
			t.Errorf("got %v, wanted %v", outId, p.out.id)
		}
		outEntry, ok := store.GetEntry(outId)
		if !ok {
			t.Errorf("new entry not found under %v", outId)
		}
		if !reflect.DeepEqual(p.out.StoreEntry, outEntry) {
			t.Errorf("got %v, wanted %v", p.out.StoreEntry, outEntry)
		}
	}
}

func TestStore_GetEntryInfo(t *testing.T) {
	store := New()
	store.NewEntry("secret", 1, 1, "auth", "testid")
	out, ok := store.GetEntryInfoHidden("testid", "http://localhost:", "/g", "/api/v1/get/")
	if !ok {
		t.Errorf("new entry not found under %v", "testid")
	}
	wanted := "http://localhost:/api/v1/get/testid"
	if out.ApiUrl != wanted {
		t.Errorf("got %v, wanted %v", out.ApiUrl, wanted)
	}
	wanted = "http://localhost:/g?id=testid"
	if out.Url != wanted {
		t.Errorf("got %v, wanted %v", out.Url, wanted)
	}
	wanted = hiddenString
	if out.Secret != wanted {
		t.Errorf("got %v, wanted %v", out.Secret, wanted)
	}
}

func TestStore_Click(t *testing.T) {
	clicks := 2
	store := New()
	store.NewEntry("secret", clicks, 1, "auth", "testid")
	_, ok := store.GetEntry("testid")
	if !ok {
		t.Errorf("new entry not found under %v", "testid")
	}
	req := httptest.NewRequest("GET", "/testid", nil)
	for i := 0; i < clicks; i++ {
		store.Click("testid", req, false)
	}
	_, ok = store.GetEntry("testid")
	if ok {
		t.Errorf("new entry found under %v, but it should not be there", "testid")
	}
}

func TestStore_Expiry(t *testing.T) {
	store := New()
	store.NewEntry("secret", 1, 150, "auth", "testid")
	_, ok := store.GetEntry("testid")
	if !ok {
		t.Errorf("new entry not found under %v", "testid")
	}
	expFactor = func(v int) time.Duration {
		return time.Millisecond * time.Duration(v)
	}
	go store.Expiry(time.Millisecond * 200)
	time.Sleep(time.Millisecond * 300)
	_, ok = store.GetEntry("testid")
	if ok {
		t.Errorf("new entry found under %v, but it should be expired", "testid")
	}
}

func TestStore_ClickReturnsEntryBeforeClick(t *testing.T) {
	store := New()
	store.NewEntry("secret", 2, 1, "auth", "testid")
	req := httptest.NewRequest("GET", "/testid", nil)
	entry, ok := store.Click("testid", req, false)
	if !ok || entry.Secret != "secret" || entry.Clicks != 0 {
		t.Errorf("got %v, %v, wanted the unclicked entry", entry, ok)
	}
	if stored, _ := store.GetEntry("testid"); stored.Clicks != 1 {
		t.Errorf("stored entry has %d clicks, wanted 1", stored.Clicks)
	}
	if _, ok := store.Click("nonexisting", req, false); ok {
		t.Errorf("click on nonexisting entry succeeded")
	}
}

// Many simultaneous clicks must not reveal a secret more often than
// max_clicks allows.
func TestStore_ClickConcurrent(t *testing.T) {
	for _, maxClicks := range []int{1, 3} {
		store := New()
		store.NewEntry("secret", maxClicks, 1, "auth", "testid")
		req := httptest.NewRequest("GET", "/testid", nil)
		var wg sync.WaitGroup
		var mu sync.Mutex
		revealed := 0
		for i := 0; i < 50; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, ok := store.Click("testid", req, false); ok {
					mu.Lock()
					revealed++
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		if revealed != maxClicks {
			t.Errorf("secret with max_clicks %d revealed %d times", maxClicks, revealed)
		}
	}
}

// Run all store operations concurrently. Meant to be run with -race.
func TestStore_ConcurrentAccess(t *testing.T) {
	store := New()
	req := httptest.NewRequest("GET", "/x", nil)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := fmt.Sprintf("id%d", i)
			store.NewEntry("secret", 2, 1, "auth", id)
			store.GetEntry(id)
			store.GetEntryInfoHidden(id, "", "/g", "/api/v1/get/")
			store.Click(id, req, false)
			store.expire(time.Now())
		}(i)
	}
	wg.Wait()
}
