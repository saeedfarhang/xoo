package auth

import (
	"crypto/sha256"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// LoginWidgetUser is the payload from Telegram Login Widget.
type LoginWidgetUser struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
	PhotoURL  string `json:"photo_url"`
	AuthDate  int64  `json:"auth_date"`
	Hash      string `json:"hash"`
}

func widgetFieldString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case json.Number:
		return t.String()
	case bool:
		if t {
			return "true"
		}
		return "false"
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return ""
		}
		return strings.Trim(string(b), `"`)
	}
}

// ValidateLoginWidgetJSON verifies Login Widget data from a JSON object,
// including every field Telegram sent except hash.
func ValidateLoginWidgetJSON(raw json.RawMessage, botToken string, maxAge time.Duration) (*TelegramUser, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, ErrInvalidInitData
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil {
		return nil, ErrInvalidInitData
	}
	return validateLoginWidgetFields(obj, botToken, maxAge)
}

func validateLoginWidgetFields(obj map[string]any, botToken string, maxAge time.Duration) (*TelegramUser, error) {
	botToken = strings.TrimSpace(strings.TrimPrefix(botToken, "bot "))
	if botToken == "" {
		return nil, ErrInvalidInitData
	}
	hash := widgetFieldString(obj["hash"])
	if hash == "" {
		return nil, ErrInvalidInitData
	}
	fields := make(map[string]string)
	for k, v := range obj {
		if k == "hash" {
			continue
		}
		s := widgetFieldString(v)
		fields[k] = s
	}
	if fields["id"] == "" || fields["auth_date"] == "" {
		return nil, ErrInvalidInitData
	}
	check := dataCheckString(fields, nil)
	secret := sha256.Sum256([]byte(botToken))
	if !hmacHexEqual(secret[:], check, hash) {
		return nil, ErrInvalidInitData
	}
	if err := checkAuthDate(fields["auth_date"], maxAge); err != nil {
		return nil, err
	}
	id, err := strconv.ParseInt(fields["id"], 10, 64)
	if err != nil || id == 0 {
		return nil, ErrInvalidInitData
	}
	return &TelegramUser{
		ID:        id,
		FirstName: fields["first_name"],
		LastName:  fields["last_name"],
		Username:  fields["username"],
	}, nil
}

// ValidateLoginWidget verifies Telegram Login Widget data:
// https://core.telegram.org/widgets/login#checking-authorization
func ValidateLoginWidget(u LoginWidgetUser, botToken string, maxAge time.Duration) (*TelegramUser, error) {
	obj := map[string]any{
		"id":         u.ID,
		"first_name": u.FirstName,
		"auth_date":  u.AuthDate,
		"hash":       u.Hash,
	}
	if u.LastName != "" {
		obj["last_name"] = u.LastName
	}
	if u.Username != "" {
		obj["username"] = u.Username
	}
	if u.PhotoURL != "" {
		obj["photo_url"] = u.PhotoURL
	}
	return validateLoginWidgetFields(obj, botToken, maxAge)
}
