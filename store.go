package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// Asset is one thing in the registry: a laptop, a car, a piece of
// land, anything with an owner and a value.
type Asset struct {
	ID        int      `json:"id"`
	Name      string   `json:"name"`
	Owner     string   `json:"owner"`
	Type      string   `json:"type"`
	Value     float64  `json:"value"`
	Documents []string `json:"documents"`
}

// HistoryEntry is one line in an asset's story: it was registered,
// changed, or handed over to a new owner.
type HistoryEntry struct {
	AssetID int    `json:"asset_id"`
	Time    string `json:"time"`
	Action  string `json:"action"`
	From    string `json:"from"`
	To      string `json:"to"`
	Note    string `json:"note"`
}

// savedData is what lives in assets.json on disk.
type savedData struct {
	Assets  []Asset        `json:"assets"`
	History []HistoryEntry `json:"history"`
	NextID  int            `json:"next_id"`
}

// Store keeps the assets in memory and saves them to a JSON file
// (assets.json by default) so they are still there after a restart.
// A plain file is enough for a small project like this: it needs no
// database server and no password in the code.
type Store struct {
	mu      sync.Mutex
	path    string
	assets  []Asset
	history []HistoryEntry
	nextID  int
}

// NewStore loads assets from path, or seeds a few assets when the
// file does not exist yet.
func NewStore(path string) (*Store, error) {
	s := &Store{path: path, nextID: 1}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			s.assets = seedAssets()
			s.nextID = len(s.assets) + 1
			for _, a := range s.assets {
				s.history = append(s.history, HistoryEntry{
					AssetID: a.ID, Time: time.Now().Format(time.RFC3339),
					Action: "registered", From: "", To: a.Owner,
					Note: "asset registered",
				})
			}
			return s, s.saveLocked()
		}
		return nil, fmt.Errorf("read store file: %w", err)
	}
	if len(data) == 0 {
		s.assets = seedAssets()
		s.nextID = len(s.assets) + 1
		return s, s.saveLocked()
	}

	var saved savedData
	if err := json.Unmarshal(data, &saved); err != nil {
		return nil, fmt.Errorf("parse store file: %w", err)
	}
	s.assets = saved.Assets
	s.history = saved.History
	s.nextID = saved.NextID
	if s.nextID <= 0 {
		s.nextID = 1
		for _, a := range s.assets {
			if a.ID >= s.nextID {
				s.nextID = a.ID + 1
			}
		}
	}
	return s, nil
}

func seedAssets() []Asset {
	return []Asset{
		{ID: 1, Name: "Dell XPS 15 laptop", Owner: "Hanna Shiferaw", Type: "Electronics", Value: 1200, Documents: []string{"receipt.pdf"}},
		{ID: 2, Name: "Toyota Corolla 2020", Owner: "Hanna Shiferaw", Type: "Vehicle", Value: 15000, Documents: []string{"logbook.pdf", "insurance.pdf"}},
		{ID: 3, Name: "Coffee farm plot, Jimma", Owner: "Abebe Kebede", Type: "Land", Value: 50000, Documents: []string{"title-deed.pdf"}},
	}
}

// saveLocked writes the current assets and history to disk through
// a temporary file, so a crash mid-write cannot leave a
// half-written file. Callers must hold s.mu.
func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(savedData{
		Assets: s.assets, History: s.history, NextID: s.nextID,
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode assets: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write store file: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("replace store file: %w", err)
	}
	return nil
}

func (s *Store) addHistory(assetID int, action, from, to, note string) {
	s.history = append(s.history, HistoryEntry{
		AssetID: assetID, Time: time.Now().Format(time.RFC3339),
		Action: action, From: from, To: to, Note: note,
	})
}

func validateAsset(a Asset) error {
	if strings.TrimSpace(a.Name) == "" {
		return fmt.Errorf("name is required")
	}
	if strings.TrimSpace(a.Owner) == "" {
		return fmt.Errorf("owner is required")
	}
	if strings.TrimSpace(a.Type) == "" {
		return fmt.Errorf("type is required")
	}
	if a.Value < 0 {
		return fmt.Errorf("value cannot be negative")
	}
	return nil
}

func (s *Store) List() []Asset {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Asset, len(s.assets))
	copy(out, s.assets)
	return out
}

// Search returns assets whose name, owner, or type contains q
// (case-insensitive). An empty q returns every asset.
func (s *Store) Search(q string) []Asset {
	s.mu.Lock()
	defer s.mu.Unlock()
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		out := make([]Asset, len(s.assets))
		copy(out, s.assets)
		return out
	}
	var out []Asset
	for _, a := range s.assets {
		if strings.Contains(strings.ToLower(a.Name), q) ||
			strings.Contains(strings.ToLower(a.Owner), q) ||
			strings.Contains(strings.ToLower(a.Type), q) {
			out = append(out, a)
		}
	}
	return out
}

func (s *Store) Get(id int) (Asset, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.assets {
		if a.ID == id {
			return a, true
		}
	}
	return Asset{}, false
}

func (s *Store) Create(a Asset) (Asset, error) {
	if err := validateAsset(a); err != nil {
		return Asset{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	a.ID = s.nextID
	s.nextID++
	if a.Documents == nil {
		a.Documents = []string{}
	}
	s.assets = append(s.assets, a)
	s.addHistory(a.ID, "registered", "", a.Owner, "asset registered")
	if err := s.saveLocked(); err != nil {
		return Asset{}, err
	}
	return a, nil
}

func (s *Store) Update(id int, a Asset) (Asset, bool, error) {
	if err := validateAsset(a); err != nil {
		return Asset{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, old := range s.assets {
		if old.ID == id {
			a.ID = id
			if a.Documents == nil {
				a.Documents = old.Documents
			}
			s.assets[i] = a
			note := "asset updated"
			if a.Owner != old.Owner {
				note = "owner changed"
			}
			s.addHistory(id, "updated", old.Owner, a.Owner, note)
			if err := s.saveLocked(); err != nil {
				return Asset{}, true, err
			}
			return a, true, nil
		}
	}
	return Asset{}, false, nil
}

func (s *Store) Delete(id int) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, a := range s.assets {
		if a.ID == id {
			s.assets = append(s.assets[:i], s.assets[i+1:]...)
			s.addHistory(id, "deleted", a.Owner, "", "asset removed from the registry")
			if err := s.saveLocked(); err != nil {
				return true, err
			}
			return true, nil
		}
	}
	return false, nil
}

// Transfer hands an asset to a new owner and writes it down in the
// history, so the old owner is never lost.
func (s *Store) Transfer(id int, newOwner string) (Asset, bool, error) {
	newOwner = strings.TrimSpace(newOwner)
	if newOwner == "" {
		return Asset{}, false, fmt.Errorf("new owner is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, a := range s.assets {
		if a.ID == id {
			if a.Owner == newOwner {
				return Asset{}, true, fmt.Errorf("asset is already owned by %s", newOwner)
			}
			oldOwner := a.Owner
			a.Owner = newOwner
			s.assets[i] = a
			s.addHistory(id, "transferred", oldOwner, newOwner, "ownership transferred")
			if err := s.saveLocked(); err != nil {
				return Asset{}, true, err
			}
			return a, true, nil
		}
	}
	return Asset{}, false, nil
}

// History returns every history entry for one asset, oldest first.
func (s *Store) History(id int) ([]HistoryEntry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for _, a := range s.assets {
		if a.ID == id {
			found = true
			break
		}
	}
	if !found {
		return nil, false
	}
	out := []HistoryEntry{}
	for _, h := range s.history {
		if h.AssetID == id {
			out = append(out, h)
		}
	}
	return out, true
}

// AllHistory returns the whole history, oldest first.
func (s *Store) AllHistory() []HistoryEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]HistoryEntry, len(s.history))
	copy(out, s.history)
	return out
}
