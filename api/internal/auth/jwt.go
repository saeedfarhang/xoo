package auth

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const SessionCookie = "xoo_token"

var (
	ErrMissingToken = errors.New("missing token")
	ErrInvalidToken = errors.New("invalid token")
)

type Claims struct {
	TelegramID int64  `json:"tid"`
	FirstName  string `json:"fn,omitempty"`
	Username   string `json:"un,omitempty"`
	jwt.RegisteredClaims
}

func authSecret() ([]byte, error) {
	s := strings.TrimSpace(os.Getenv("AUTH_SECRET"))
	if s == "" {
		return nil, fmt.Errorf("AUTH_SECRET is required")
	}
	return []byte(s), nil
}

func IssueToken(user *TelegramUser, ttl time.Duration) (string, error) {
	secret, err := authSecret()
	if err != nil {
		return "", err
	}
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	now := time.Now()
	claims := Claims{
		TelegramID: user.ID,
		FirstName:  user.FirstName,
		Username:   user.Username,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   fmt.Sprintf("%d", user.ID),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return t.SignedString(secret)
}

func ParseToken(tokenStr string) (*Claims, error) {
	if strings.TrimSpace(tokenStr) == "" {
		return nil, ErrMissingToken
	}
	secret, err := authSecret()
	if err != nil {
		return nil, err
	}
	tok, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, ErrInvalidToken
		}
		return secret, nil
	})
	if err != nil || !tok.Valid {
		return nil, ErrInvalidToken
	}
	claims, ok := tok.Claims.(*Claims)
	if !ok || claims.TelegramID == 0 {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

func ExtractBearer(authHeader string) string {
	const p = "bearer "
	if len(authHeader) > len(p) && strings.EqualFold(authHeader[:len(p)], p) {
		return strings.TrimSpace(authHeader[len(p):])
	}
	return ""
}

func TokenFromRequest(r *http.Request) string {
	if t := ExtractBearer(r.Header.Get("Authorization")); t != "" {
		return t
	}
	if c, err := r.Cookie(SessionCookie); err == nil {
		return c.Value
	}
	return ""
}

func SetSessionCookie(w http.ResponseWriter, token string, secure bool, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(ttl.Seconds()),
	})
}

func ClearSessionCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func UserFromClaims(c *Claims) *TelegramUser {
	return &TelegramUser{
		ID:        c.TelegramID,
		FirstName: c.FirstName,
		Username:  c.Username,
	}
}
