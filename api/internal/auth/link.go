package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"
)

const linkTokenTTL = 7 * 24 * time.Hour

type linkPayload struct {
	ID  int64  `json:"id"`
	Fn  string `json:"fn,omitempty"`
	Un  string `json:"un,omitempty"`
	Exp int64  `json:"exp"`
}

func linkKey() ([]byte, error) {
	secret, err := authSecret()
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(secret)
	return sum[:], nil
}

func LinkTokenTTL() time.Duration {
	if v := strings.TrimSpace(os.Getenv("TELEGRAM_LINK_TTL")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
	}
	return linkTokenTTL
}

// IssueLinkToken encrypts the Telegram user id (AES-GCM) for Mini App URLs.
func IssueLinkToken(user *TelegramUser, ttl time.Duration) (string, error) {
	if user == nil || user.ID == 0 {
		return "", ErrInvalidToken
	}
	if ttl == 0 {
		ttl = LinkTokenTTL()
	}
	key, err := linkKey()
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(linkPayload{
		ID:  user.ID,
		Fn:  user.FirstName,
		Un:  user.Username,
		Exp: time.Now().Add(ttl).Unix(),
	})
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, raw, nil)
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

// ParseLinkToken decrypts a Mini App URL token into a Telegram user.
func ParseLinkToken(tokenStr string) (*TelegramUser, error) {
	tokenStr = strings.TrimSpace(tokenStr)
	if tokenStr == "" {
		return nil, ErrMissingToken
	}
	key, err := linkKey()
	if err != nil {
		return nil, err
	}
	raw, err := base64.RawURLEncoding.DecodeString(tokenStr)
	if err != nil {
		return nil, ErrInvalidToken
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	ns := gcm.NonceSize()
	if len(raw) < ns+gcm.Overhead() {
		return nil, ErrInvalidToken
	}
	plain, err := gcm.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return nil, ErrInvalidToken
	}
	var p linkPayload
	if err := json.Unmarshal(plain, &p); err != nil || p.ID == 0 {
		return nil, ErrInvalidToken
	}
	if p.Exp > 0 && time.Now().Unix() > p.Exp {
		return nil, ErrExpiredInitData
	}
	return &TelegramUser{
		ID:        p.ID,
		FirstName: p.Fn,
		Username:  p.Un,
	}, nil
}
