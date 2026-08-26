package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/xooshe/xoo/api/internal/auth"
)

var (
	resetReqLimiter = auth.NewSimpleLimiter(15*time.Minute, 4)
	resetTryLimiter = auth.NewSimpleLimiter(15*time.Minute, 10)
	telegramHTTP    = &http.Client{Timeout: 8 * time.Second}
	dummyResetWait  = 220 * time.Millisecond
)

func (a *API) handlePasswordResetRequest(w http.ResponseWriter, r *http.Request) {
	if !a.telegramAuthReady() {
		writeError(w, http.StatusServiceUnavailable, "telegram auth unavailable")
		return
	}
	ip := clientKey(r)
	if !resetReqLimiter.Allow("rstip:" + ip) {
		writeError(w, http.StatusTooManyRequests, "too many attempts")
		return
	}
	var body struct {
		Username string `json:"username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	login, err := auth.NormalizeLoginUsername(body.Username)
	if err != nil {
		a.resetDummy()
		a.writeResetAccepted(w)
		return
	}
	if !resetReqLimiter.Allow("rstu:" + login) {
		writeError(w, http.StatusTooManyRequests, "too many attempts")
		return
	}
	u, hash, err := a.Store.GetUserByLoginUsername(login)
	if err != nil || u == nil || hash == "" {
		a.resetDummy()
		a.writeResetAccepted(w)
		return
	}
	if err := a.issuePasswordReset(u.TelegramID); err != nil {
		log.Printf("password reset issue user=%d: %v", u.TelegramID, err)
	}
	a.writeResetAccepted(w)
}

func (a *API) handlePasswordResetConfirm(w http.ResponseWriter, r *http.Request) {
	if !resetTryLimiter.Allow("rstok:" + clientKey(r)) {
		writeError(w, http.StatusTooManyRequests, "too many attempts")
		return
	}
	var body struct {
		Username string `json:"username"`
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	login, err := auth.NormalizeLoginUsername(body.Username)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid reset code")
		return
	}
	if err := auth.ValidatePassword(body.Password); err != nil {
		writeError(w, http.StatusBadRequest, "weak password")
		return
	}
	u, _, err := a.Store.GetUserByLoginUsername(login)
	if err != nil || u == nil {
		a.resetDummy()
		writeError(w, http.StatusBadRequest, "invalid reset code")
		return
	}
	if err := a.consumePasswordReset(u.TelegramID, body.Code); err != nil {
		writeError(w, http.StatusBadRequest, "invalid reset code")
		return
	}
	pwHash, err := auth.HashPassword(body.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save credentials")
		return
	}
	if err := a.Store.SetUserCredentials(u.TelegramID, login, pwHash); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save credentials")
		return
	}
	_ = a.Store.DeletePasswordReset(u.TelegramID)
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
	dbUser, _ := a.Store.GetUser(u.TelegramID)
	writeJSON(w, http.StatusOK, map[string]any{
		"token": token,
		"user":  mePayload(tg, dbUser),
	})
}

func (a *API) handleMePasswordResetRequest(w http.ResponseWriter, r *http.Request) {
	if !a.telegramAuthReady() {
		writeError(w, http.StatusServiceUnavailable, "telegram auth unavailable")
		return
	}
	uid := currentUser(r).ID
	if !resetReqLimiter.Allow("rstid:" + strconv.FormatInt(uid, 10)) {
		writeError(w, http.StatusTooManyRequests, "too many attempts")
		return
	}
	u, err := a.Store.GetUser(uid)
	if err != nil || u == nil || !u.HasPassword {
		a.resetDummy()
		a.writeResetAccepted(w)
		return
	}
	if err := a.issuePasswordReset(uid); err != nil {
		log.Printf("password reset issue user=%d: %v", uid, err)
	}
	a.writeResetAccepted(w)
}

func (a *API) handleMePasswordResetConfirm(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := auth.ValidatePassword(body.Password); err != nil {
		writeError(w, http.StatusBadRequest, "weak password")
		return
	}
	uid := currentUser(r).ID
	u, err := a.Store.GetUser(uid)
	if err != nil || u == nil || u.LoginUsername == nil || strings.TrimSpace(*u.LoginUsername) == "" {
		writeError(w, http.StatusBadRequest, "invalid reset code")
		return
	}
	if err := a.consumePasswordReset(uid, body.Code); err != nil {
		writeError(w, http.StatusBadRequest, "invalid reset code")
		return
	}
	pwHash, err := auth.HashPassword(body.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save credentials")
		return
	}
	if err := a.Store.SetUserCredentials(uid, *u.LoginUsername, pwHash); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save credentials")
		return
	}
	_ = a.Store.DeletePasswordReset(uid)
	fresh, _ := a.Store.GetUser(uid)
	writeJSON(w, http.StatusOK, mePayload(currentUser(r), fresh))
}

func (a *API) writeResetAccepted(w http.ResponseWriter) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) resetDummy() {
	_ = auth.ResetCodeMatch("00", 0, "000000")
	time.Sleep(dummyResetWait)
}

func (a *API) issuePasswordReset(telegramID int64) error {
	code, err := auth.GenerateResetCode()
	if err != nil {
		return err
	}
	hash, err := auth.HashResetCode(telegramID, code)
	if err != nil {
		return err
	}
	if err := a.Store.PutPasswordReset(telegramID, hash, auth.ResetExpiresAt()); err != nil {
		return err
	}
	if err := a.sendTelegramHTML(telegramID, auth.ResetTelegramHTML(code)); err != nil {
		log.Printf("password reset dm user=%d: %v", telegramID, err)
	}
	return nil
}

func (a *API) consumePasswordReset(telegramID int64, code string) error {
	row, err := a.Store.GetPasswordReset(telegramID)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			log.Printf("password reset get user=%d: %v", telegramID, err)
		}
		a.resetDummy()
		return errors.New("invalid reset code")
	}
	if time.Now().After(row.ExpiresAt) || row.Attempts >= auth.ResetMaxAttempts {
		_ = a.Store.DeletePasswordReset(telegramID)
		return errors.New("invalid reset code")
	}
	if !auth.ResetCodeMatch(row.CodeHash, telegramID, code) {
		n, incErr := a.Store.IncrementResetAttempts(telegramID)
		if incErr == nil && n >= auth.ResetMaxAttempts {
			_ = a.Store.DeletePasswordReset(telegramID)
		}
		return errors.New("invalid reset code")
	}
	return nil
}

func (a *API) sendTelegramHTML(chatID int64, text string) error {
	if !a.telegramAuthReady() {
		return errors.New("telegram auth unavailable")
	}
	endpoint := "https://api.telegram.org/bot" + a.BotToken + "/sendMessage"
	form := url.Values{}
	form.Set("chat_id", strconv.FormatInt(chatID, 10))
	form.Set("text", text)
	form.Set("parse_mode", "HTML")
	form.Set("disable_web_page_preview", "true")
	res, err := telegramHTTP.PostForm(endpoint, form)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
	if res.StatusCode >= 300 {
		return errors.New(strings.TrimSpace(string(body)))
	}
	return nil
}
