package handlers

import (
	"bytes"
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"github.com/xooshe/xoo/api/internal/export"
)

func (a *API) handleExportNote(w http.ResponseWriter, r *http.Request) {
	note, err := a.Store.GetNote(currentUser(r).ID, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "note not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to export note")
		return
	}
	name := export.NoteFileName(note.Title)
	body := []byte(note.Body)
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", export.ContentDisposition(name))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (a *API) handleExportWorkspace(w http.ResponseWriter, r *http.Request) {
	uid := currentUser(r).ID
	root, err := a.Store.GetWorkspace(uid, r.PathValue("id"))
	if err != nil {
		if writeWorkspaceErr(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to export workspace")
		return
	}
	workspaces, err := a.Store.ListWorkspaces(uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export workspace")
		return
	}
	notes, err := a.Store.ListNotes(uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export workspace")
		return
	}
	entries := export.WorkspaceTree(*root, workspaces, notes)
	var buf bytes.Buffer
	if err := export.WriteZip(&buf, entries); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to export workspace")
		return
	}
	name := export.ZipFileName(root.Title)
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", export.ContentDisposition(name))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}
