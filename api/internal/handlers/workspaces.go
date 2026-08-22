package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/xooshe/xoo/api/internal/db"
)

func writeWorkspaceErr(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, db.ErrCycle):
		writeError(w, http.StatusBadRequest, "cannot move a workspace into itself")
		return true
	case errors.Is(err, db.ErrInvalidParent):
		writeError(w, http.StatusBadRequest, "invalid workspace")
		return true
	case errors.Is(err, sql.ErrNoRows):
		writeError(w, http.StatusNotFound, "not found")
		return true
	default:
		return false
	}
}

func (a *API) handleGraph(w http.ResponseWriter, r *http.Request) {
	var parentID *string
	if v := strings.TrimSpace(r.URL.Query().Get("parent_id")); v != "" {
		parentID = &v
	}
	g, err := a.Store.GetGraph(currentUser(r).ID, parentID)
	if err != nil {
		if writeWorkspaceErr(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load graph")
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (a *API) handleListWorkspaces(w http.ResponseWriter, r *http.Request) {
	list, err := a.Store.ListWorkspaces(currentUser(r).ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list workspaces")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) handleGetWorkspace(w http.ResponseWriter, r *http.Request) {
	ws, err := a.Store.GetWorkspace(currentUser(r).ID, r.PathValue("id"))
	if err != nil {
		if writeWorkspaceErr(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to get workspace")
		return
	}
	writeJSON(w, http.StatusOK, ws)
}

func (a *API) handleCreateWorkspace(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title    string  `json:"title"`
		ParentID *string `json:"parent_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	ws, err := a.Store.CreateWorkspace(currentUser(r).ID, body.Title, body.ParentID)
	if err != nil {
		if writeWorkspaceErr(w, err) {
			return
		}
		log.Printf("create workspace: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to create workspace")
		return
	}
	writeJSON(w, http.StatusCreated, ws)
}

func (a *API) handleUpdateWorkspace(w http.ResponseWriter, r *http.Request) {
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	var title *string
	if v, ok := raw["title"]; ok {
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			writeError(w, http.StatusBadRequest, "invalid title")
			return
		}
		title = &s
	}
	var parentID *string
	setParent := false
	if v, ok := raw["parent_id"]; ok {
		setParent = true
		if string(v) != "null" {
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				writeError(w, http.StatusBadRequest, "invalid parent_id")
				return
			}
			parentID = &s
		}
	}
	ws, err := a.Store.UpdateWorkspace(currentUser(r).ID, r.PathValue("id"), title, parentID, setParent)
	if err != nil {
		if writeWorkspaceErr(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update workspace")
		return
	}
	writeJSON(w, http.StatusOK, ws)
}

func (a *API) handleDeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	if err := a.Store.DeleteWorkspace(currentUser(r).ID, r.PathValue("id")); err != nil {
		if writeWorkspaceErr(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete workspace")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) handleMoveNote(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WorkspaceID *string `json:"workspace_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	note, err := a.Store.SetNoteWorkspace(currentUser(r).ID, r.PathValue("id"), body.WorkspaceID)
	if err != nil {
		if writeWorkspaceErr(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to move note")
		return
	}
	writeJSON(w, http.StatusOK, note)
}

func (a *API) handleMoveChecklist(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WorkspaceID *string `json:"workspace_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	list, err := a.Store.SetChecklistWorkspace(currentUser(r).ID, r.PathValue("id"), body.WorkspaceID)
	if err != nil {
		if writeWorkspaceErr(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to move checklist")
		return
	}
	writeJSON(w, http.StatusOK, list)
}
