package auth

import (
	"os"
	"testing"
	"time"
)

func TestIssueAndParseToken(t *testing.T) {
	_ = os.Setenv("AUTH_SECRET", "unit-test-secret")
	tok, err := IssueToken(&TelegramUser{ID: 7, FirstName: "Ada", Username: "ada"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := ParseToken(tok)
	if err != nil {
		t.Fatal(err)
	}
	if claims.TelegramID != 7 {
		t.Fatalf("tid=%d", claims.TelegramID)
	}
}
