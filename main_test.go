package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "assets.json")
	store, err := NewStore(path)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return store
}

func newTestMux(store *Store) *http.ServeMux {
	return buildMux(store)
}

func doRequest(t *testing.T, mux http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != "" {
		reader = bytes.NewReader([]byte(body))
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestHealth(t *testing.T) {
	store := newTestStore(t)
	rec := doRequest(t, newTestMux(store), http.MethodGet, "/health", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("health: got %d, want 200", rec.Code)
	}
}

func TestListSeeds(t *testing.T) {
	store := newTestStore(t)
	rec := doRequest(t, newTestMux(store), http.MethodGet, "/assets", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: got %d, want 200", rec.Code)
	}
	var assets []Asset
	if err := json.Unmarshal(rec.Body.Bytes(), &assets); err != nil {
		t.Fatalf("list: bad json: %v", err)
	}
	if len(assets) != 3 {
		t.Fatalf("list: got %d assets, want 3 seeds", len(assets))
	}
}

func TestGetAnd404(t *testing.T) {
	store := newTestStore(t)
	mux := newTestMux(store)

	rec := doRequest(t, mux, http.MethodGet, "/assets/1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get: got %d, want 200", rec.Code)
	}
	var asset Asset
	if err := json.Unmarshal(rec.Body.Bytes(), &asset); err != nil {
		t.Fatalf("get: bad json: %v", err)
	}
	if asset.Name != "Dell XPS 15 laptop" {
		t.Fatalf("get: name %q, want laptop", asset.Name)
	}

	rec = doRequest(t, mux, http.MethodGet, "/assets/999", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get missing: got %d, want 404", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodGet, "/assets/abc", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("get bad id: got %d, want 400", rec.Code)
	}
}

func TestCreateAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "assets.json")
	store, err := NewStore(path)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	mux := newTestMux(store)

	rec := doRequest(t, mux, http.MethodPost, "/assets",
		`{"name":"Office desk","owner":"Sara Tesfaye","type":"Furniture","value":300,"documents":["invoice.pdf"]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: got %d, want 201: %s", rec.Code, rec.Body.String())
	}
	var created Asset
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("create: bad json: %v", err)
	}
	if created.ID != 4 {
		t.Fatalf("create: id %d, want 4", created.ID)
	}

	// Reload from the same file: the new asset must still be there.
	reloaded, err := NewStore(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if _, found := reloaded.Get(4); !found {
		t.Fatalf("reload: asset 4 not found, persistence failed")
	}
}

func TestCreateValidation(t *testing.T) {
	store := newTestStore(t)
	mux := newTestMux(store)

	cases := []string{
		`{"owner":"A","type":"Electronics","value":10}`,
		`{"name":"Phone","type":"Electronics","value":10}`,
		`{"name":"Phone","owner":"A","value":10}`,
		`{"name":"Phone","owner":"A","type":"Electronics","value":-5}`,
	}
	for _, body := range cases {
		rec := doRequest(t, mux, http.MethodPost, "/assets", body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("create %s: got %d, want 400", body, rec.Code)
		}
	}

	rec := doRequest(t, mux, http.MethodPost, "/assets", `{not json`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("create bad json: got %d, want 400", rec.Code)
	}
}

func TestUpdateAndDelete(t *testing.T) {
	store := newTestStore(t)
	mux := newTestMux(store)

	rec := doRequest(t, mux, http.MethodPut, "/assets/2",
		`{"name":"Toyota Corolla 2020","owner":"Hanna Shiferaw","type":"Vehicle","value":14000,"documents":["logbook.pdf"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("update: got %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var updated Asset
	if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
		t.Fatalf("update: bad json: %v", err)
	}
	if updated.Value != 14000 {
		t.Fatalf("update: value %v, want 14000", updated.Value)
	}

	rec = doRequest(t, mux, http.MethodPut, "/assets/999",
		`{"name":"X","owner":"Y","type":"Z","value":1}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("update missing: got %d, want 404", rec.Code)
	}

	rec = doRequest(t, mux, http.MethodDelete, "/assets/3", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete: got %d, want 204", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodGet, "/assets/3", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete: got %d, want 404", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodDelete, "/assets/999", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("delete missing: got %d, want 404", rec.Code)
	}
}

func TestSearch(t *testing.T) {
	store := newTestStore(t)
	mux := newTestMux(store)

	rec := doRequest(t, mux, http.MethodGet, "/assets?q=toyota", "")
	var assets []Asset
	if err := json.Unmarshal(rec.Body.Bytes(), &assets); err != nil {
		t.Fatalf("search: bad json: %v", err)
	}
	if len(assets) != 1 || assets[0].ID != 2 {
		t.Fatalf("search toyota: got %d assets, want the car", len(assets))
	}

	rec = doRequest(t, mux, http.MethodGet, "/assets?q=hanna", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &assets); err != nil {
		t.Fatalf("search owner: bad json: %v", err)
	}
	if len(assets) != 2 {
		t.Fatalf("search hanna: got %d, want 2", len(assets))
	}

	rec = doRequest(t, mux, http.MethodGet, "/assets?q=land", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &assets); err != nil {
		t.Fatalf("search type: bad json: %v", err)
	}
	if len(assets) != 1 || assets[0].Type != "Land" {
		t.Fatalf("search land: got %d, want the farm plot", len(assets))
	}

	rec = doRequest(t, mux, http.MethodGet, "/assets?q=zzz", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &assets); err != nil {
		t.Fatalf("search none: bad json: %v", err)
	}
	if len(assets) != 0 {
		t.Fatalf("search zzz: got %d, want 0", len(assets))
	}
}

func TestTransferAndHistory(t *testing.T) {
	store := newTestStore(t)
	mux := newTestMux(store)

	rec := doRequest(t, mux, http.MethodPost, "/assets/1/transfer", `{"new_owner":"Sara Tesfaye"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("transfer: got %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var transferred Asset
	if err := json.Unmarshal(rec.Body.Bytes(), &transferred); err != nil {
		t.Fatalf("transfer: bad json: %v", err)
	}
	if transferred.Owner != "Sara Tesfaye" {
		t.Fatalf("transfer: owner %q, want Sara Tesfaye", transferred.Owner)
	}

	// History must show the registration and the transfer.
	rec = doRequest(t, mux, http.MethodGet, "/assets/1/history", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("history: got %d, want 200", rec.Code)
	}
	var history []HistoryEntry
	if err := json.Unmarshal(rec.Body.Bytes(), &history); err != nil {
		t.Fatalf("history: bad json: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("history: got %d entries, want 2", len(history))
	}
	last := history[len(history)-1]
	if last.Action != "transferred" || last.From != "Hanna Shiferaw" || last.To != "Sara Tesfaye" {
		t.Fatalf("history last: %+v, want transfer Hanna -> Sara", last)
	}

	// Transferring to the same owner, or to nobody, is refused.
	rec = doRequest(t, mux, http.MethodPost, "/assets/1/transfer", `{"new_owner":"Sara Tesfaye"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("transfer same owner: got %d, want 400", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodPost, "/assets/1/transfer", `{"new_owner":""}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("transfer empty owner: got %d, want 400", rec.Code)
	}
	rec = doRequest(t, mux, http.MethodPost, "/assets/999/transfer", `{"new_owner":"Sara Tesfaye"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("transfer missing: got %d, want 404", rec.Code)
	}

	// History of a missing asset is a 404.
	rec = doRequest(t, mux, http.MethodGet, "/assets/999/history", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("history missing: got %d, want 404", rec.Code)
	}
}

func TestEmptyStoreFileSeeds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "assets.json")
	if err := os.WriteFile(path, []byte{}, 0o644); err != nil {
		t.Fatalf("write empty file: %v", err)
	}
	store, err := NewStore(path)
	if err != nil {
		t.Fatalf("NewStore empty file: %v", err)
	}
	if len(store.List()) != 3 {
		t.Fatalf("empty file: got %d assets, want 3 seeds", len(store.List()))
	}
}
