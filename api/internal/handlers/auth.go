package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/xooshe/xoo/api/internal/auth"
	"github.com/xooshe/xoo/api/internal/models"
)

var authLimiter = auth.NewSimpleLimiter(time.Minute, 12)

func clientKey(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		if i := strings.Index(xff, ","); i >= 0 {
			xff = strings.TrimSpace(xff[:i])
		}
		if xff != "" {
			return xff
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (a *API) cookieSecure(r *http.Request) bool {
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("COOKIE_SECURE"))); v == "1" || v == "true" {
		return true
	}
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("COOKIE_SECURE"))); v == "0" || v == "false" {
		return false
	}
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (a *API) issueSession(w http.ResponseWriter, r *http.Request, user *auth.TelegramUser) (string, error) {
	_ = a.Store.UpsertUser(models.User{
		TelegramID: user.ID,
		Username:   user.Username,
		FirstName:  user.FirstName,
	})
	ttl := 7 * 24 * time.Hour
	token, err := auth.IssueToken(user, ttl)
	if err != nil {
		return "", err
	}
	auth.SetSessionCookie(w, token, a.cookieSecure(r), ttl)
	return token, nil
}

func (a *API) logAuthReq(r *http.Request, stage string) {
	log.Printf("auth %s ip=%s host=%s origin=%q referer=%q xf-proto=%q xf-host=%q ua=%q",
		stage,
		clientKey(r),
		r.Host,
		r.Header.Get("Origin"),
		r.Header.Get("Referer"),
		r.Header.Get("X-Forwarded-Proto"),
		r.Header.Get("X-Forwarded-Host"),
		r.UserAgent(),
	)
}

func (a *API) handleAuthProbe(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	raw, _ := json.Marshal(body)
	a.logAuthReq(r, "probe")
	log.Printf("auth probe client=%s", raw)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) telegramAuthReady() bool {
	t := strings.TrimSpace(a.BotToken)
	return t != "" && t != "dev-token"
}

func (a *API) handleAuthTelegram(w http.ResponseWriter, r *http.Request) {
	if !a.telegramAuthReady() {
		writeError(w, http.StatusServiceUnavailable, "telegram auth unavailable")
		return
	}
	if !authLimiter.Allow("tg:" + clientKey(r)) {
		writeError(w, http.StatusTooManyRequests, "too many attempts")
		return
	}
	var body struct {
		InitData  string          `json:"init_data"`
		LinkToken string          `json:"link_token"`
		Widget    json.RawMessage `json:"widget"`
		Probe     map[string]any  `json:"probe"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		a.logAuthReq(r, "telegram-bad-json")
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}

	a.logAuthReq(r, "telegram")
	if len(body.Probe) > 0 {
		raw, _ := json.Marshal(body.Probe)
		log.Printf("auth telegram probe=%s", raw)
	}

	maxAge := auth.AuthMaxAge()
	var user *auth.TelegramUser
	var err error
	method := "none"
	switch {
	case strings.TrimSpace(body.LinkToken) != "":
		method = "link_token"
		log.Printf("auth telegram method=link_token %s bot=%s",
			auth.LinkTokenSummary(body.LinkToken), auth.TokenFingerprint(a.BotToken))
		user, err = auth.ParseLinkToken(body.LinkToken)
	case strings.TrimSpace(body.InitData) != "":
		method = "init_data"
		log.Printf("auth telegram method=init_data %s bot=%s max_age=%s",
			auth.InitDataSummary(body.InitData), auth.TokenFingerprint(a.BotToken), maxAge)
		user, err = auth.ValidateInitData(body.InitData, a.BotToken, maxAge)
	case len(body.Widget) > 0 && string(body.Widget) != "null":
		method = "widget"
		log.Printf("auth telegram method=widget payload_len=%d bot=%s",
			len(body.Widget), auth.TokenFingerprint(a.BotToken))
		user, err = auth.ValidateLoginWidgetJSON(body.Widget, a.BotToken, maxAge)
	default:
		log.Printf("auth telegram method=none (missing credentials)")
		writeError(w, http.StatusBadRequest, "init_data, link_token, or widget required")
		return
	}
	if err != nil {
		log.Printf("auth telegram FAIL method=%s err=%v", method, err)
		if errors.Is(err, auth.ErrExpiredInitData) {
			writeError(w, http.StatusUnauthorized, "telegram login expired")
			return
		}
		writeError(w, http.StatusUnauthorized, "invalid telegram auth")
		return
	}

	log.Printf("auth telegram OK method=%s telegram_id=%d username=%s", method, user.ID, user.Username)

	token, err := a.issueSession(w, r, user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to issue session")
		return
	}
	dbUser, _ := a.Store.GetUser(user.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"token": token,
		"user":  mePayload(user, dbUser),
	})
}

func (a *API) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if !authLimiter.Allow("pw:" + clientKey(r)) {
		writeError(w, http.StatusTooManyRequests, "too many attempts")
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	login, err := auth.NormalizeLoginUsername(body.Username)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if !authLimiter.Allow("pwuser:" + login) {
		writeError(w, http.StatusTooManyRequests, "too many attempts")
		return
	}
	u, hash, err := a.Store.GetUserByLoginUsername(login)
	if err != nil || !auth.CheckPassword(hash, body.Password) {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	tg := &auth.TelegramUser{
		ID:        u.TelegramID,
		FirstName: u.FirstName,
		Username:  u.Username,
	}
	token, err := a.issueSession(w, r, tg)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to issue session")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token": token,
		"user":  mePayload(tg, u),
	})
}

func (a *API) handleAuthDev(w http.ResponseWriter, r *http.Request) {
	if !a.DevMode {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	user := &auth.TelegramUser{ID: 1, FirstName: "Dev", Username: "dev"}
	token, err := a.issueSession(w, r, user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to issue session")
		return
	}
	dbUser, _ := a.Store.GetUser(user.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"token": token,
		"user":  mePayload(user, dbUser),
	})
}

func (a *API) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	auth.ClearSessionCookie(w, a.cookieSecure(r))
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) handleSetCredentials(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username        string `json:"username"`
		Password        string `json:"password"`
		CurrentPassword string `json:"current_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	login, err := auth.NormalizeLoginUsername(body.Username)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid username")
		return
	}
	if err := auth.ValidatePassword(body.Password); err != nil {
		writeError(w, http.StatusBadRequest, "weak password")
		return
	}

	uid := currentUser(r).ID
	existing, err := a.Store.GetUser(uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "user not found")
		return
	}
	if existing.HasPassword {
		ok, err := a.verifyCurrentPassword(uid, body.CurrentPassword)
		if err != nil || !ok {
			writeError(w, http.StatusUnauthorized, "current password required")
			return
		}
	}

	taken, err := a.Store.LoginUsernameTaken(login, uid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check username")
		return
	}
	if taken {
		writeError(w, http.StatusConflict, "username taken")
		return
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save credentials")
		return
	}
	if err := a.Store.SetUserCredentials(uid, login, hash); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save credentials")
		return
	}
	u, _ := a.Store.GetUser(uid)
	writeJSON(w, http.StatusOK, mePayload(currentUser(r), u))
}

func (a *API) verifyCurrentPassword(telegramID int64, password string) (bool, error) {
	hash, err := a.Store.GetPasswordHash(telegramID)
	if err != nil {
		return false, err
	}
	if hash == "" {
		return false, nil
	}
	return auth.CheckPassword(hash, password), nil
}

func mePayload(tg *auth.TelegramUser, u *models.User) map[string]any {
	out := map[string]any{
		"id":           tg.ID,
		"first_name":   tg.FirstName,
		"username":     tg.Username,
		"has_password": false,
	}
	if u != nil {
		out["login_username"] = u.LoginUsername
		out["has_password"] = u.HasPassword
		if u.FirstName != "" {
			out["first_name"] = u.FirstName
		}
		if u.Username != "" {
			out["username"] = u.Username
		}
	}
	return out
}
