package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "9020"
	}
	assetFile := os.Getenv("ASSETS_FILE")
	if assetFile == "" {
		assetFile = "assets.json"
	}

	store, err := NewStore(assetFile)
	if err != nil {
		log.Fatalf("cannot open asset store: %v", err)
	}

	server := &http.Server{
		Addr:         ":" + port,
		Handler:      buildMux(store),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}
	log.Printf("asset registry listening on port %s", port)
	log.Fatal(server.ListenAndServe())
}

// buildMux wires every route to the store. Tests use this same
// function, so the tests run the real server routes.
func buildMux(store *Store) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", healthHandler)
	mux.HandleFunc("/history", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		writeJSON(w, http.StatusOK, store.AllHistory())
	})
	mux.HandleFunc("/assets", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			listAssetsHandler(store, w, r)
		case http.MethodPost:
			createAssetHandler(store, w, r)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	})
	mux.HandleFunc("/assets/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/assets/")
		// /assets/{id}/transfer and /assets/{id}/history
		if strings.Contains(rest, "/") {
			parts := strings.Split(rest, "/")
			id, ok := parseID(parts[0], w)
			if !ok {
				return
			}
			switch parts[1] {
			case "transfer":
				if r.Method != http.MethodPost {
					writeError(w, http.StatusMethodNotAllowed, "method not allowed")
					return
				}
				transferAssetHandler(store, w, r, id)
			case "history":
				if r.Method != http.MethodGet {
					writeError(w, http.StatusMethodNotAllowed, "method not allowed")
					return
				}
				assetHistoryHandler(store, w, id)
			default:
				writeError(w, http.StatusNotFound, "not found")
			}
			return
		}
		id, ok := parseID(rest, w)
		if !ok {
			return
		}
		switch r.Method {
		case http.MethodGet:
			getAssetHandler(store, w, id)
		case http.MethodPut:
			updateAssetHandler(store, w, r, id)
		case http.MethodDelete:
			deleteAssetHandler(store, w, id)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	})

	return mux
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// parseID takes the id out of a path like /assets/3. It writes a
// 400 itself and returns false when the id is bad.
func parseID(text string, w http.ResponseWriter) (int, bool) {
	if text == "" || strings.Contains(text, "/") {
		writeError(w, http.StatusBadRequest, "bad asset id")
		return 0, false
	}
	id, err := strconv.Atoi(text)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "bad asset id")
		return 0, false
	}
	return id, true
}

func listAssetsHandler(store *Store, w http.ResponseWriter, r *http.Request) {
	assets := store.Search(r.URL.Query().Get("q"))
	writeJSON(w, http.StatusOK, assets)
}

func getAssetHandler(store *Store, w http.ResponseWriter, id int) {
	asset, found := store.Get(id)
	if !found {
		writeError(w, http.StatusNotFound, "asset not found")
		return
	}
	writeJSON(w, http.StatusOK, asset)
}

func createAssetHandler(store *Store, w http.ResponseWriter, r *http.Request) {
	var asset Asset
	if err := json.NewDecoder(r.Body).Decode(&asset); err != nil {
		writeError(w, http.StatusBadRequest, "bad json")
		return
	}
	created, err := store.Create(asset)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func updateAssetHandler(store *Store, w http.ResponseWriter, r *http.Request, id int) {
	var asset Asset
	if err := json.NewDecoder(r.Body).Decode(&asset); err != nil {
		writeError(w, http.StatusBadRequest, "bad json")
		return
	}
	updated, found, err := store.Update(id, asset)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "asset not found")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func deleteAssetHandler(store *Store, w http.ResponseWriter, id int) {
	deleted, err := store.Delete(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not delete asset")
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "asset not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func transferAssetHandler(store *Store, w http.ResponseWriter, r *http.Request, id int) {
	var body struct {
		NewOwner string `json:"new_owner"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "bad json")
		return
	}
	transferred, found, err := store.Transfer(id, body.NewOwner)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "asset not found")
		return
	}
	writeJSON(w, http.StatusOK, transferred)
}

func assetHistoryHandler(store *Store, w http.ResponseWriter, id int) {
	history, found := store.History(id)
	if !found {
		writeError(w, http.StatusNotFound, "asset not found")
		return
	}
	writeJSON(w, http.StatusOK, history)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
