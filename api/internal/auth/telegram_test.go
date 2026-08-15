package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"
)

func makeInitData(botToken string, userJSON string, authDate int64) string {
	vals := url.Values{}
	vals.Set("auth_date", fmt.Sprintf("%d", authDate))
	vals.Set("user", userJSON)
	keys := []string{"auth_date", "user"}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%s", k, vals.Get(k)))
	}
	dataCheck := strings.Join(parts, "\n")
	sk := hmac.New(sha256.New, []byte("WebAppData"))
	sk.Write([]byte(botToken))
	secret := sk.Sum(nil)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(dataCheck))
	vals.Set("hash", hex.EncodeToString(mac.Sum(nil)))
	return vals.Encode()
}

func TestValidateInitData(t *testing.T) {
	token := "123456:ABC"
	user := `{"id":42,"first_name":"Ada","username":"ada"}`
	init := makeInitData(token, user, time.Now().Unix())
	u, err := ValidateInitData(init, token, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if u.ID != 42 || u.Username != "ada" {
		t.Fatalf("unexpected user: %+v", u)
	}
}

func TestValidateInitDataRejectsBadHash(t *testing.T) {
	token := "123456:ABC"
	init := makeInitData(token, `{"id":1,"first_name":"x"}`, time.Now().Unix())
	_, err := ValidateInitData(init+"x", token, time.Hour)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestValidateInitDataPlusInName(t *testing.T) {
	token := "123456:ABC"
	user := `{"id":7,"first_name":"A+B"}`
	init := makeInitData(token, user, time.Now().Unix())
	u, err := ValidateInitData(init, token, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if u.FirstName != "A+B" {
		t.Fatalf("first_name %q", u.FirstName)
	}
}

func TestValidateInitDataWithSignature(t *testing.T) {
	token := "123456:ABC"
	user := `{"id":42,"first_name":"Ada","username":"ada"}`
	authDate := time.Now().Unix()
	fields := map[string]string{
		"auth_date": fmt.Sprintf("%d", authDate),
		"query_id":  "AAHdF6IQAAAAAN0XohDhrOrc",
		"signature": "fake-ed25519-sig",
		"user":      user,
	}
	keys := []string{"auth_date", "query_id", "signature", "user"}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%s", k, fields[k]))
	}
	dataCheck := strings.Join(parts, "\n")
	sk := hmac.New(sha256.New, []byte("WebAppData"))
	sk.Write([]byte(token))
	mac := hmac.New(sha256.New, sk.Sum(nil))
	mac.Write([]byte(dataCheck))
	vals := url.Values{}
	for k, v := range fields {
		vals.Set(k, v)
	}
	vals.Set("hash", hex.EncodeToString(mac.Sum(nil)))
	u, err := ValidateInitData(vals.Encode(), token, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if u.ID != 42 {
		t.Fatalf("id=%d", u.ID)
	}
}

func TestValidateInitDataExpired(t *testing.T) {
	token := "123456:ABC"
	init := makeInitData(token, `{"id":1,"first_name":"x"}`, time.Now().Add(-48*time.Hour).Unix())
	_, err := ValidateInitData(init, token, 24*time.Hour)
	if !errors.Is(err, ErrExpiredInitData) {
		t.Fatalf("got %v", err)
	}
}
