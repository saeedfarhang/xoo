package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	ErrMissingInitData = errors.New("missing init data")
	ErrInvalidInitData = errors.New("invalid init data")
	ErrExpiredInitData = errors.New("expired init data")
)

type TelegramUser struct {
	ID           int64  `json:"id"`
	FirstName    string `json:"first_name"`
	LastName     string `json:"last_name"`
	Username     string `json:"username"`
	LanguageCode string `json:"language_code"`
	IsPremium    bool   `json:"is_premium"`
}

// AuthMaxAge is how long Mini App / Login Widget data stays acceptable.
// Telegram recommends checking auth_date and discarding data older than about a day.
func AuthMaxAge() time.Duration {
	if v := strings.TrimSpace(os.Getenv("TELEGRAM_AUTH_MAX_AGE")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
	}
	return 24 * time.Hour
}

// parseTelegramQuery parses initData. QueryUnescape does not treat '+' as space;
// ParseQuery does — Telegram clients use both encodings.
func parseTelegramQuery(raw string) (map[string]string, error) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "?")
	if raw == "" {
		return nil, ErrMissingInitData
	}
	out := make(map[string]string)
	for _, pair := range strings.Split(raw, "&") {
		if pair == "" {
			continue
		}
		key, val, _ := strings.Cut(pair, "=")
		k, err := url.QueryUnescape(key)
		if err != nil {
			return nil, ErrInvalidInitData
		}
		v, err := url.QueryUnescape(val)
		if err != nil {
			return nil, ErrInvalidInitData
		}
		out[k] = v
	}
	return out, nil
}

func parseTelegramQueryCandidates(raw string) ([]map[string]string, error) {
	primary, err := parseTelegramQuery(raw)
	if err != nil {
		return nil, err
	}
	out := []map[string]string{primary}
	if parsed, err := url.ParseQuery(raw); err == nil {
		alt := make(map[string]string, len(parsed))
		for k, vs := range parsed {
			if len(vs) > 0 {
				alt[k] = vs[0]
			}
		}
		if !mapsEqual(primary, alt) {
			out = append(out, alt)
		}
	}
	return out, nil
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func checkAuthDate(authDateStr string, maxAge time.Duration) error {
	if maxAge <= 0 {
		return nil
	}
	authDate, err := strconv.ParseInt(authDateStr, 10, 64)
	if err != nil || authDate <= 0 {
		return ErrInvalidInitData
	}
	issued := time.Unix(authDate, 0)
	now := time.Now()
	if issued.After(now.Add(5 * time.Minute)) {
		return ErrInvalidInitData
	}
	if now.Sub(issued) > maxAge {
		return ErrExpiredInitData
	}
	return nil
}

func webAppSecret(botToken string) []byte {
	secretKey := hmac.New(sha256.New, []byte("WebAppData"))
	secretKey.Write([]byte(botToken))
	return secretKey.Sum(nil)
}

func dataCheckString(fields map[string]string, skip map[string]bool) string {
	keys := make([]string, 0, len(fields))
	for k := range fields {
		if skip[k] {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%s", k, fields[k]))
	}
	return strings.Join(parts, "\n")
}

func hmacHexEqual(secret []byte, data, hash string) bool {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(data))
	expected := hex.EncodeToString(mac.Sum(nil))
	got := strings.ToLower(strings.TrimSpace(hash))
	return hmac.Equal([]byte(expected), []byte(got))
}

func initDataHashOK(values map[string]string, botToken, hash string) bool {
	secret := webAppSecret(botToken)
	// First-party HMAC uses every field except hash (signature stays in the check string).
	if hmacHexEqual(secret, dataCheckString(values, map[string]bool{"hash": true}), hash) {
		return true
	}
	// Older clients / some docs omit signature from the HMAC input.
	return hmacHexEqual(secret, dataCheckString(values, map[string]bool{"hash": true, "signature": true}), hash)
}

// ValidateInitData verifies Telegram WebApp initData per
// https://core.telegram.org/bots/webapps#validating-data-received-via-the-mini-app
func ValidateInitData(initData, botToken string, maxAge time.Duration) (*TelegramUser, error) {
	botToken = strings.TrimSpace(strings.TrimPrefix(botToken, "bot "))
	if initData == "" {
		return nil, ErrMissingInitData
	}
	if botToken == "" {
		return nil, ErrInvalidInitData
	}
	candidates, err := parseTelegramQueryCandidates(initData)
	if err != nil {
		return nil, err
	}
	var values map[string]string
	for _, cand := range candidates {
		hash := cand["hash"]
		if hash == "" {
			continue
		}
		if initDataHashOK(cand, botToken, hash) {
			values = cand
			break
		}
	}
	if values == nil {
		return nil, ErrInvalidInitData
	}
	if err := checkAuthDate(values["auth_date"], maxAge); err != nil {
		return nil, err
	}

	userJSON := values["user"]
	if userJSON == "" {
		return nil, ErrInvalidInitData
	}
	var user TelegramUser
	if err := json.Unmarshal([]byte(userJSON), &user); err != nil {
		return nil, ErrInvalidInitData
	}
	if user.ID == 0 {
		return nil, ErrInvalidInitData
	}
	return &user, nil
}

// ExtractInitData pulls init data from Authorization: tma <data> or X-Telegram-Init-Data.
func ExtractInitData(authHeader, xHeader string) string {
	if strings.HasPrefix(strings.ToLower(authHeader), "tma ") {
		return strings.TrimSpace(authHeader[4:])
	}
	if xHeader != "" {
		return xHeader
	}
	return ""
}
