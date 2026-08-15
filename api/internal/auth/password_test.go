package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"testing"
	"time"
)

func TestValidateLoginWidget(t *testing.T) {
	token := "123456:ABC"
	u := LoginWidgetUser{
		ID:        99,
		FirstName: "Ada",
		Username:  "ada",
		AuthDate:  time.Now().Unix(),
	}
	fields := map[string]string{
		"auth_date":  strconv.FormatInt(u.AuthDate, 10),
		"first_name": u.FirstName,
		"id":         strconv.FormatInt(u.ID, 10),
		"username":   u.Username,
	}
	keys := []string{"auth_date", "first_name", "id", "username"}
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%s", k, fields[k]))
	}
	dataCheck := ""
	for i, p := range parts {
		if i > 0 {
			dataCheck += "\n"
		}
		dataCheck += p
	}
	secret := sha256.Sum256([]byte(token))
	mac := hmac.New(sha256.New, secret[:])
	mac.Write([]byte(dataCheck))
	u.Hash = hex.EncodeToString(mac.Sum(nil))

	got, err := ValidateLoginWidget(u, token, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != 99 || got.Username != "ada" {
		t.Fatalf("unexpected: %+v", got)
	}
}

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("secretpass")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(hash, "secretpass") {
		t.Fatal("expected match")
	}
	if CheckPassword(hash, "wrong") {
		t.Fatal("expected mismatch")
	}
}

func TestNormalizeLoginUsername(t *testing.T) {
	u, err := NormalizeLoginUsername("Ada_1")
	if err != nil || u != "ada_1" {
		t.Fatalf("got %q %v", u, err)
	}
	if _, err := NormalizeLoginUsername("ab"); err == nil {
		t.Fatal("expected error")
	}
}
