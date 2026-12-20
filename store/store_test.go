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
	store.NewEntry("secret", 1, 1, "auth", "fresh")
	store.mu.Lock()
	store.entries["old"] = StoreEntry{"secret", 1, 0, time.Now().Add(-25 * time.Hour), 1, "auth"}
	store.mu.Unlock()
	go store.Expiry(time.Millisecond * 10)
	time.Sleep(time.Millisecond * 50)
	if _, ok := store.GetEntry("old"); ok {
		t.Errorf("entry found under %v, but it should be expired", "old")
	}
	if _, ok := store.GetEntry("fresh"); !ok {
		t.Errorf("entry %v expired too early", "fresh")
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

func TestStore_ExportImport(t *testing.T) {
	src := New()
	src.NewEntry("secret1", 3, 2, "a@example.org", "id1")
	src.NewEntry("secret2", 1, 5, "b@example.org", "id2")
	req := httptest.NewRequest("GET", "/id1", nil)
	src.Click("id1", req, false)

	dump := src.Export()
	if dump.Version != DumpVersion || len(dump.Secrets) != 2 {
		t.Fatalf("unexpected dump: %v", dump)
	}
	dst := New()
	added, skipped, err := dst.Import(dump)
	if err != nil || added != 2 || skipped != 0 {
		t.Fatalf("got added=%d skipped=%d err=%v, wanted 2, 0, nil", added, skipped, err)
	}
	if !reflect.DeepEqual(src.Export(), dst.Export()) {
		t.Errorf("imported store differs:\n%v\n%v", src.Export(), dst.Export())
	}
	// clicks and creation date must survive, so the secret keeps its limits
	if e, _ := dst.GetEntry("id1"); e.Clicks != 1 {
		t.Errorf("imported entry has %d clicks, wanted 1", e.Clicks)
	}
}

func TestStore_ExportIsCopy(t *testing.T) {
	st := New()
	st.NewEntry("secret", 1, 1, "auth", "id")
	dump := st.Export()
	dump.Secrets["id"] = StoreEntry{Secret: "changed"}
	delete(dump.Secrets, "id")
	if e, ok := st.GetEntry("id"); !ok || e.Secret != "secret" {
		t.Errorf("changing the export changed the store")
	}
}

func TestStore_ImportSkips(t *testing.T) {
	now := time.Now()
	valid := StoreEntry{"s", 2, 0, now.Add(-time.Hour), 1, "auth"}
	with := func(f func(*StoreEntry)) StoreEntry {
		e := valid
		f(&e)
		return e
	}
	tests := map[string]struct {
		id    string
		entry StoreEntry
	}{
		"expired":         {"a", with(func(e *StoreEntry) { e.DateAdded = now.Add(-48 * time.Hour) })},
		"used up":         {"b", with(func(e *StoreEntry) { e.Clicks = 2 })},
		"negative clicks": {"c", with(func(e *StoreEntry) { e.Clicks = -1 })},
		"no max clicks":   {"d", with(func(e *StoreEntry) { e.MaxClicks = 0 })},
		"no validity":     {"e", with(func(e *StoreEntry) { e.ValidFor = 0 })},
		"date in future":  {"f", with(func(e *StoreEntry) { e.DateAdded = now.Add(time.Hour) })},
		"date missing":    {"g", with(func(e *StoreEntry) { e.DateAdded = time.Time{} })},
		"empty id":        {"", valid},
		"existing id":     {"existing", valid},
	}
	for label, test := range tests {
		t.Run(label, func(t *testing.T) {
			st := New()
			st.NewEntry("original", 1, 1, "auth", "existing")
			added, skipped, err := st.Import(Dump{Version: DumpVersion, Secrets: map[string]StoreEntry{test.id: test.entry}})
			if err != nil || added != 0 || skipped != 1 {
				t.Errorf("got added=%d skipped=%d err=%v, wanted 0, 1, nil", added, skipped, err)
			}
			if e, _ := st.GetEntry("existing"); e.Secret != "original" {
				t.Errorf("existing entry was overwritten")
			}
		})
	}
	t.Run("valid", func(t *testing.T) {
		st := New()
		added, skipped, err := st.Import(Dump{Version: DumpVersion, Secrets: map[string]StoreEntry{"v": valid}})
		if err != nil || added != 1 || skipped != 0 {
			t.Errorf("got added=%d skipped=%d err=%v, wanted 1, 0, nil", added, skipped, err)
		}
	})
}

func TestStore_ImportWrongVersion(t *testing.T) {
	st := New()
	if _, _, err := st.Import(Dump{Version: 99}); err == nil {
		t.Errorf("import of unknown dump version succeeded")
	}
}

// A dump taken before a secret was used up must not bring it back.
func TestStore_ImportDoesNotReviveUsedSecrets(t *testing.T) {
	st := New()
	st.NewEntry("secret", 1, 1, "auth", "id")
	before := st.Export()
	req := httptest.NewRequest("GET", "/id", nil)
	st.Click("id", req, false)

	added, skipped, err := st.Import(before)
	if err != nil || added != 0 || skipped != 1 {
		t.Errorf("got added=%d skipped=%d err=%v, wanted 0, 1, nil", added, skipped, err)
	}
	if _, ok := st.Click("id", req, false); ok {
		t.Errorf("used up secret was revived by import")
	}

	// the used ids move on with the next export, so the old dump stays
	// harmless after another restart
	restarted := New()
	restarted.Import(st.Export())
	added, skipped, _ = restarted.Import(before)
	if added != 0 || skipped != 1 {
		t.Errorf("after restart: got added=%d skipped=%d, wanted 0, 1", added, skipped)
	}
}

func TestStore_UsedIdsExpire(t *testing.T) {
	st := New()
	st.NewEntry("secret", 1, 1, "auth", "id")
	st.Click("id", httptest.NewRequest("GET", "/id", nil), false)
	if len(st.Export().Used) != 1 {
		t.Fatalf("used up secret not remembered")
	}
	st.expire(time.Now().Add(25 * time.Hour))
	if len(st.Export().Used) != 0 {
		t.Errorf("used id kept after the secret would have expired")
	}
	// expired used ids in a dump are not taken over
	other := New()
	other.Import(Dump{Version: DumpVersion, Used: map[string]time.Time{"old": time.Now().Add(-time.Hour)}})
	if len(other.Export().Used) != 0 {
		t.Errorf("expired used id was imported")
	}
}

func TestStore_ClickNotify(t *testing.T) {
	defer func(old func(string, string)) { notifyMail = old }(notifyMail)
	var notified []string
	notifyMail = func(to, msg string) { notified = append(notified, to) }
	st := New()
	st.NewEntry("secret", 5, 1, "owner@example.org", "owned")
	st.NewEntry("secret", 5, 1, "", "ownerless")
	req := httptest.NewRequest("GET", "/x", nil)
	st.Click("owned", req, false)
	st.Click("owned", req, true)
	st.Click("ownerless", req, true)
	if !reflect.DeepEqual(notified, []string{"owner@example.org"}) {
		t.Errorf("got notifications to %q, wanted only one to the owner", notified)
	}
}
