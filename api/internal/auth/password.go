package auth

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const bcryptCost = 12

var (
	ErrWeakPassword   = errors.New("password must be at least 8 characters")
	ErrInvalidUsername = errors.New("username must be 3–32 chars: a-z, 0-9, underscore")
)

var loginUsernameRe = regexp.MustCompile(`^[a-z0-9_]{3,32}$`)

func NormalizeLoginUsername(s string) (string, error) {
	u := strings.ToLower(strings.TrimSpace(s))
	if !loginUsernameRe.MatchString(u) {
		return "", ErrInvalidUsername
	}
	return u, nil
}

func ValidatePassword(pw string) error {
	if utf8.RuneCountInString(pw) < 8 {
		return ErrWeakPassword
	}
	return nil
}

func HashPassword(pw string) (string, error) {
	if err := ValidatePassword(pw); err != nil {
		return "", err
	}
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcryptCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(b), nil
}

func CheckPassword(hash, pw string) bool {
	if hash == "" || pw == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}
