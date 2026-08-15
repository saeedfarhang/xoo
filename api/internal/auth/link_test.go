package auth

import (
	"os"
	"testing"
	"time"
)

func TestLinkTokenRoundTrip(t *testing.T) {
	_ = os.Setenv("AUTH_SECRET", "unit-test-secret")
	tok, err := IssueLinkToken(&TelegramUser{ID: 42, FirstName: "Ada", Username: "ada"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if tok == "" {
		t.Fatal("empty token")
	}
	u, err := ParseLinkToken(tok)
	if err != nil {
		t.Fatal(err)
	}
	if u.ID != 42 || u.Username != "ada" || u.FirstName != "Ada" {
		t.Fatalf("got %+v", u)
	}
}

func TestLinkTokenExpired(t *testing.T) {
	_ = os.Setenv("AUTH_SECRET", "unit-test-secret")
	tok, err := IssueLinkToken(&TelegramUser{ID: 1, FirstName: "x"}, -time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ParseLinkToken(tok)
	if err != ErrExpiredInitData {
		t.Fatalf("got %v", err)
	}
}

func TestLinkTokenTamper(t *testing.T) {
	_ = os.Setenv("AUTH_SECRET", "unit-test-secret")
	tok, err := IssueLinkToken(&TelegramUser{ID: 1, FirstName: "x"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ParseLinkToken(tok + "ab")
	if err != ErrInvalidToken {
		t.Fatalf("got %v", err)
	}
}
