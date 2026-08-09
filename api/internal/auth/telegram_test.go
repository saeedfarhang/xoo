package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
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
