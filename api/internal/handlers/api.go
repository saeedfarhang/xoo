package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/xooshe/xoo/api/internal/auth"
	"github.com/xooshe/xoo/api/internal/db"
	"github.com/xooshe/xoo/api/internal/models"
)

type contextKey string

const userKey contextKey = "telegram_user"

type API struct {
	Store    *db.Store
	BotToken string
	CORS     string
	DevMode  bool // when true, accept X-Dev-User-Id without initData
}

func (a *API) Router() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.handleHealth)
	mux.HandleFunc("POST /api/auth/telegram", a.handleAuthTelegram)
	mux.HandleFunc("POST /api/auth/probe", a.handleAuthProbe)
	mux.HandleFunc("POST /api/auth/login", a.handleAuthLogin)
	mux.HandleFunc("POST /api/auth/password-reset", a.handlePasswordResetRequest)
	mux.HandleFunc("POST /api/auth/password-reset/confirm", a.handlePasswordResetConfirm)
	mux.HandleFunc("POST /api/auth/dev", a.handleAuthDev)
	mux.HandleFunc("POST /api/auth/logout", a.handleAuthLogout)
	mux.HandleFunc("GET /api/me", a.withAuth(a.handleMe))
	mux.HandleFunc("PUT /api/me/credentials", a.withAuth(a.handleSetCredentials))
	mux.HandleFunc("POST /api/me/password-reset", a.withAuth(a.handleMePasswordResetRequest))
	mux.HandleFunc("POST /api/me/password-reset/confirm", a.withAuth(a.handleMePasswordResetConfirm))
	mux.HandleFunc("GET /api/graph", a.withAuth(a.handleGraph))
	mux.HandleFunc("GET /api/workspaces", a.withAuth(a.handleListWorkspaces))
	mux.HandleFunc("POST /api/workspaces", a.withAuth(a.handleCreateWorkspace))
	mux.HandleFunc("GET /api/workspaces/{id}", a.withAuth(a.handleGetWorkspace))
	mux.HandleFunc("PATCH /api/workspaces/{id}", a.withAuth(a.handleUpdateWorkspace))
	mux.HandleFunc("DELETE /api/workspaces/{id}", a.withAuth(a.handleDeleteWorkspace))
	mux.HandleFunc("GET /api/workspaces/{id}/export", a.withAuth(a.handleExportWorkspace))
	mux.HandleFunc("GET /api/notes", a.withAuth(a.handleListNotes))
	mux.HandleFunc("POST /api/notes", a.withAuth(a.handleCreateNote))
	mux.HandleFunc("GET /api/notes/{id}/export", a.withAuth(a.handleExportNote))
	mux.HandleFunc("GET /api/notes/{id}", a.withAuth(a.handleGetNote))
	mux.HandleFunc("PATCH /api/notes/{id}", a.withAuth(a.handleUpdateNote))
	mux.HandleFunc("PATCH /api/notes/{id}/workspace", a.withAuth(a.handleMoveNote))
	mux.HandleFunc("DELETE /api/notes/{id}", a.withAuth(a.handleDeleteNote))
	mux.HandleFunc("GET /api/checklists", a.withAuth(a.handleListChecklists))
	mux.HandleFunc("POST /api/checklists", a.withAuth(a.handleCreateChecklist))
	mux.HandleFunc("POST /api/checklists/bulk-delete", a.withAuth(a.handleBulkDeleteChecklists))
	mux.HandleFunc("GET /api/checklists/{id}", a.withAuth(a.handleGetChecklist))
	mux.HandleFunc("PATCH /api/checklists/{id}", a.withAuth(a.handleUpdateChecklist))
	mux.HandleFunc("PATCH /api/checklists/{id}/workspace", a.withAuth(a.handleMoveChecklist))
	mux.HandleFunc("DELETE /api/checklists/{id}", a.withAuth(a.handleDeleteChecklist))
	mux.HandleFunc("POST /api/checklists/{id}/restore-day", a.withAuth(a.handleRestoreSeriesDay))
	mux.HandleFunc("POST /api/checklists/{id}/items", a.withAuth(a.handleAddItem))
	mux.HandleFunc("POST /api/checklists/{id}/items/reorder", a.withAuth(a.handleReorderItems))
	mux.HandleFunc("PATCH /api/checklists/{id}/items/{itemId}", a.withAuth(a.handleUpdateItem))
	mux.HandleFunc("DELETE /api/checklists/{id}/items/{itemId}", a.withAuth(a.handleDeleteItem))
	return a.cors(mux)
}

func (a *API) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := a.CORS
		if origin == "" {
			origin = "*"
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		if origin != "*" {
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}
		allowHeaders := "Content-Type, Authorization, X-Telegram-Init-Data"
		if a.DevMode {
			allowHeaders += ", X-Dev-User-Id"
		}
		w.Header().Set("Access-Control-Allow-Headers", allowHeaders)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Expose-Headers", "Content-Disposition")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		next.ServeHTTP(w, r)
	})
}

func (a *API) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var user *auth.TelegramUser

		if tok := auth.TokenFromRequest(r); tok != "" {
			claims, err := auth.ParseToken(tok)
			if err != nil {
				writeError(w, http.StatusUnauthorized, "invalid session")
				return
			}
			user = auth.UserFromClaims(claims)
			_ = a.Store.UpsertUser(models.User{
				TelegramID: user.ID,
				Username:   user.Username,
				FirstName:  user.FirstName,
			})
		} else if initData := auth.ExtractInitData(r.Header.Get("Authorization"), r.Header.Get("X-Telegram-Init-Data")); initData != "" {
			if !a.telegramAuthReady() {
				writeError(w, http.StatusUnauthorized, "telegram auth unavailable")
				return
			}
			u, err := auth.ValidateInitData(initData, a.BotToken, auth.AuthMaxAge())
			if err != nil {
				log.Printf("auth tma-header FAIL path=%s %s err=%v bot=%s",
					r.URL.Path, auth.InitDataSummary(initData), err, auth.TokenFingerprint(a.BotToken))
				if errors.Is(err, auth.ErrExpiredInitData) {
					writeError(w, http.StatusUnauthorized, "telegram login expired")
					return
				}
				writeError(w, http.StatusUnauthorized, "invalid telegram auth")
				return
			}
			user = u
			_ = a.Store.UpsertUser(models.User{
				TelegramID: user.ID,
				Username:   user.Username,
				FirstName:  user.FirstName,
			})
		} else if a.DevMode {
			devID := r.Header.Get("X-Dev-User-Id")
			if devID == "" {
				writeError(w, http.StatusUnauthorized, "missing auth")
				return
			}
			var id int64
			if _, err := parseInt64(devID, &id); err != nil || id == 0 {
				writeError(w, http.StatusUnauthorized, "invalid dev user")
				return
			}
			user = &auth.TelegramUser{ID: id, FirstName: "Dev", Username: "dev"}
			_ = a.Store.UpsertUser(models.User{
				TelegramID: user.ID,
				Username:   user.Username,
				FirstName:  user.FirstName,
			})
		} else {
			writeError(w, http.StatusUnauthorized, "missing auth")
			return
		}

		ctx := context.WithValue(r.Context(), userKey, user)
		next(w, r.WithContext(ctx))
	}
}

func currentUser(r *http.Request) *auth.TelegramUser {
	u, _ := r.Context().Value(userKey).(*auth.TelegramUser)
	return u
}

func (a *API) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) handleMe(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	dbUser, _ := a.Store.GetUser(u.ID)
	writeJSON(w, http.StatusOK, mePayload(u, dbUser))
}

func (a *API) handleListNotes(w http.ResponseWriter, r *http.Request) {
	notes, err := a.Store.ListNotes(currentUser(r).ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list notes")
		return
	}
	writeJSON(w, http.StatusOK, notes)
}

func (a *API) handleCreateNote(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title       string  `json:"title"`
		Body        string  `json:"body"`
		WorkspaceID *string `json:"workspace_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if strings.TrimSpace(body.Title) == "" {
		body.Title = "Untitled"
	}
	note, err := a.Store.CreateNote(currentUser(r).ID, body.Title, body.Body, body.WorkspaceID)
	if err != nil {
		if writeWorkspaceErr(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create note")
		return
	}
	writeJSON(w, http.StatusCreated, note)
}

func (a *API) handleGetNote(w http.ResponseWriter, r *http.Request) {
	note, err := a.Store.GetNote(currentUser(r).ID, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "note not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to get note")
		return
	}
	writeJSON(w, http.StatusOK, note)
}

func (a *API) handleUpdateNote(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	note, err := a.Store.UpdateNote(currentUser(r).ID, r.PathValue("id"), body.Title, body.Body)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "note not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update note")
		return
	}
	writeJSON(w, http.StatusOK, note)
}

func (a *API) handleDeleteNote(w http.ResponseWriter, r *http.Request) {
	if err := a.Store.DeleteNote(currentUser(r).ID, r.PathValue("id")); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "note not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete note")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) handleListChecklists(w http.ResponseWriter, r *http.Request) {
	lists, err := a.Store.ListChecklists(currentUser(r).ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list checklists")
		return
	}
	writeJSON(w, http.StatusOK, lists)
}

func (a *API) handleCreateChecklist(w http.ResponseWriter, r *http.Request) {
	var body models.ChecklistInput
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if strings.TrimSpace(body.Title) == "" {
		body.Title = "Checklist"
	}
	list, err := a.Store.CreateChecklist(currentUser(r).ID, body)
	if err != nil {
		if writeWorkspaceErr(w, err) {
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create checklist")
		return
	}
	writeJSON(w, http.StatusCreated, list)
}

func (a *API) handleGetChecklist(w http.ResponseWriter, r *http.Request) {
	list, err := a.Store.GetChecklist(currentUser(r).ID, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "checklist not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to get checklist")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) handleUpdateChecklist(w http.ResponseWriter, r *http.Request) {
	var body models.ChecklistInput
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	list, err := a.Store.UpdateChecklist(currentUser(r).ID, r.PathValue("id"), body)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "checklist not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update checklist")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) handleDeleteChecklist(w http.ResponseWriter, r *http.Request) {
	scope := r.URL.Query().Get("scope")
	if err := a.Store.DeleteChecklistScoped(currentUser(r).ID, r.PathValue("id"), scope); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "checklist not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete checklist")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) handleRestoreSeriesDay(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Date string `json:"date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	list, err := a.Store.RestoreSeriesDay(currentUser(r).ID, r.PathValue("id"), body.Date)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "checklist not found")
			return
		}
		msg := err.Error()
		switch {
		case strings.Contains(msg, "not a repeating"):
			writeError(w, http.StatusBadRequest, "not a repeating series")
			return
		case strings.Contains(msg, "date required"):
			writeError(w, http.StatusBadRequest, "date required")
			return
		case strings.Contains(msg, "invalid date") || strings.Contains(msg, "date"):
			writeError(w, http.StatusBadRequest, "invalid date")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to restore day")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) handleBulkDeleteChecklists(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs   []string `json:"ids"`
		Scope string   `json:"scope"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if len(body.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "ids required")
		return
	}
	if len(body.IDs) > 200 {
		writeError(w, http.StatusBadRequest, "too many ids")
		return
	}
	n, err := a.Store.DeleteChecklistsScoped(currentUser(r).ID, body.IDs, body.Scope)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete checklists")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"deleted": n})
}

func (a *API) handleAddItem(w http.ResponseWriter, r *http.Request) {
	var body models.ItemInput
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if body.Text == nil || strings.TrimSpace(*body.Text) == "" {
		writeError(w, http.StatusBadRequest, "text required")
		return
	}
	item, err := a.Store.AddItem(currentUser(r).ID, r.PathValue("id"), body)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "checklist not found")
			return
		}
		if strings.Contains(err.Error(), "text required") {
			writeError(w, http.StatusBadRequest, "text required")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to add item")
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (a *API) handleReorderItems(w http.ResponseWriter, r *http.Request) {
	var body models.ReorderItemsInput
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if len(body.ItemIDs) == 0 {
		writeError(w, http.StatusBadRequest, "item_ids required")
		return
	}
	items, err := a.Store.ReorderItems(currentUser(r).ID, r.PathValue("id"), body.ItemIDs, body.ApplyScope)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "checklist not found")
			return
		}
		msg := err.Error()
		switch {
		case strings.Contains(msg, "item_ids required"):
			writeError(w, http.StatusBadRequest, "item_ids required")
			return
		case strings.Contains(msg, "item_ids"):
			writeError(w, http.StatusBadRequest, "item_ids must include every item")
			return
		case strings.Contains(msg, "unknown item"):
			writeError(w, http.StatusBadRequest, "unknown item")
			return
		case strings.Contains(msg, "duplicate item"):
			writeError(w, http.StatusBadRequest, "duplicate item")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to reorder items")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (a *API) handleUpdateItem(w http.ResponseWriter, r *http.Request) {
	var body models.ItemInput
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	item, err := a.Store.UpdateItem(currentUser(r).ID, r.PathValue("id"), r.PathValue("itemId"), body)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "item not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update item")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (a *API) handleDeleteItem(w http.ResponseWriter, r *http.Request) {
	scope := r.URL.Query().Get("scope")
	var apply *string
	if strings.TrimSpace(scope) != "" {
		apply = &scope
	}
	if err := a.Store.DeleteItem(currentUser(r).ID, r.PathValue("id"), r.PathValue("itemId"), apply); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "item not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete item")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func parseInt64(s string, out *int64) (int, error) {
	var n int64
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, errors.New("not a number")
		}
		n = n*10 + int64(c-'0')
	}
	*out = n
	return 0, nil
}
