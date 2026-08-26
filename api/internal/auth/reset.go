package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"html"
	"strings"
	"time"
	"unicode"
)

const (
	ResetCodeTTL     = 10 * time.Minute
	ResetMaxAttempts = 5
	resetCodeModulus = 1_000_000
)

func GenerateResetCode() (string, error) {
	var buf [4]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	n := binary.BigEndian.Uint32(buf[:]) % resetCodeModulus
	return fmt.Sprintf("%06d", n), nil
}

func NormalizeResetCode(code string) string {
	var b strings.Builder
	b.Grow(6)
	for _, r := range strings.TrimSpace(code) {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func HashResetCode(telegramID int64, code string) (string, error) {
	secret, err := authSecret()
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = fmt.Fprintf(mac, "pwreset:%d:%s", telegramID, NormalizeResetCode(code))
	return hex.EncodeToString(mac.Sum(nil)), nil
}

func ResetCodeMatch(hash string, telegramID int64, code string) bool {
	want, err := HashResetCode(telegramID, code)
	if err != nil || hash == "" || want == "" {
		return false
	}
	return hmac.Equal([]byte(hash), []byte(want))
}

func ResetExpiresAt() time.Time {
	return time.Now().Add(ResetCodeTTL)
}

func ResetTelegramHTML(code string) string {
	safe := html.EscapeString(NormalizeResetCode(code))
	return "<b>Reset your backup password</b>\n\n" +
		"Someone asked to reset the Biblique backup login for this Telegram account.\n\n" +
		"Your code: <code>" + safe + "</code>\n" +
		"It expires in 10 minutes.\n\n" +
		"Enter it on the sign-in screen, or in Account if you’re already in the app.\n\n" +
		"<i>If this wasn’t you, ignore this message. Your password stays the same.</i>"
}
