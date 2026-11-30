// Package server wires the diff, model and notes packages into HTTP handlers.
package server

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"

	"docdiff/internal/diff"
	"docdiff/internal/model"
	"docdiff/internal/notes"
)

//go:embed web
var webAssets embed.FS

// Deps groups the backend collaborators of the handlers.
type Deps struct {
	Model       model.Client
	Notes       *notes.Store
	MockHandler http.Handler
}

// NewMux builds the application router using only the standard library.
func NewMux(deps Deps) (http.Handler, error) {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/compare", handleCompare)
	mux.HandleFunc("POST /api/summarize", handleSummarize(deps.Model))
	mux.HandleFunc("GET /api/notes", handleListNotes(deps.Notes))
	mux.HandleFunc("POST /api/notes", handleCreateNote(deps.Notes))
	mux.HandleFunc("DELETE /api/notes/{id}", handleDeleteNote(deps.Notes))
	if deps.MockHandler != nil {
		mux.Handle("POST /mock-model/v1/chat/completions",
			http.StripPrefix("/mock-model", deps.MockHandler))
	}

	static, err := fs.Sub(webAssets, "web")
	if err != nil {
		return nil, err
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.ServeFileFS(w, r, static, "index.html")
	})
	return mux, nil
}

type compareResponse struct {
	OldName string     `json:"oldName"`
	NewName string     `json:"newName"`
	Rows    []diff.Row `json:"rows"`
}

func handleCompare(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid multipart form: "+err.Error())
		return
	}
	oldFile, oldHeader, err := r.FormFile("old")
	if err != nil {
		writeError(w, http.StatusBadRequest, "missing old markdown file")
		return
	}
	defer oldFile.Close()
	newFile, newHeader, err := r.FormFile("new")
	if err != nil {
		writeError(w, http.StatusBadRequest, "missing new markdown file")
		return
	}
	defer newFile.Close()

	oldSource, err := readLimited(oldFile)
	if err != nil {
		writeError(w, http.StatusBadRequest, "old file unreadable: "+err.Error())
		return
	}
	newSource, err := readLimited(newFile)
	if err != nil {
		writeError(w, http.StatusBadRequest, "new file unreadable: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, compareResponse{
		OldName: oldHeader.Filename,
		NewName: newHeader.Filename,
		Rows:    diff.Compare(string(oldSource), string(newSource)),
	})
}

func handleSummarize(client model.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req model.Request
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid summarize request: "+err.Error())
			return
		}
		summaries, err := client.Summarize(r.Context(), req)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "model failure: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"model":     model.MockName,
			"summaries": summaries,
		})
	}
}

func handleListNotes(store *notes.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		items, err := store.List(r.URL.Query().Get("sessionId"))
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"notes": items})
	}
}

func handleCreateNote(store *notes.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var note notes.Note
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&note); err != nil {
			writeError(w, http.StatusBadRequest, "invalid note: "+err.Error())
			return
		}
		saved, err := store.Add(note)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, saved)
	}
}

func handleDeleteNote(store *notes.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		found, err := store.Delete(r.PathValue("id"))
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if !found {
			writeError(w, http.StatusNotFound, "note not found")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
