package auth

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

func Redact(s string, keep int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if keep < 0 {
		keep = 0
	}
	if len(s) <= keep {
		return s
	}
	return s[:keep] + fmt.Sprintf("…(len=%d)", len(s))
}

func TokenFingerprint(token string) string {
	token = strings.TrimSpace(token)
	if token == "" {
		return "empty"
	}
	if i := strings.Index(token, ":"); i > 0 && i+5 < len(token) {
		return token[:i] + ":…" + token[len(token)-4:]
	}
	if len(token) <= 8 {
		return "set"
	}
	return "…" + token[len(token)-4:]
}

func InitDataSummary(initData string) string {
	fields, err := parseTelegramQuery(initData)
	if err != nil {
		return fmt.Sprintf("parse_error=%v len=%d", err, len(initData))
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	authDate := fields["auth_date"]
	age := "n/a"
	if n, err := strconv.ParseInt(authDate, 10, 64); err == nil && n > 0 {
		age = time.Since(time.Unix(n, 0)).Truncate(time.Second).String()
	}
	return fmt.Sprintf("keys=%s auth_date=%s age=%s hash_len=%d user_len=%d",
		strings.Join(keys, ","), authDate, age, len(fields["hash"]), len(fields["user"]))
}

func LinkTokenSummary(token string) string {
	token = strings.TrimSpace(token)
	u, err := ParseLinkToken(token)
	if err != nil {
		return fmt.Sprintf("len=%d prefix=%s err=%v", len(token), Redact(token, 8), err)
	}
	return fmt.Sprintf("len=%d prefix=%s ok id=%d user=%s", len(token), Redact(token, 8), u.ID, u.Username)
}
