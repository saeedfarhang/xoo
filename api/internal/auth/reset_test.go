package auth

import "testing"

func TestResetCodeRoundTrip(t *testing.T) {
	t.Setenv("AUTH_SECRET", "test-reset-secret")
	code, err := GenerateResetCode()
	if err != nil {
		t.Fatal(err)
	}
	if len(code) != 6 {
		t.Fatalf("len %d", len(code))
	}
	hash, err := HashResetCode(42, code)
	if err != nil {
		t.Fatal(err)
	}
	if !ResetCodeMatch(hash, 42, code) {
		t.Fatal("expected match")
	}
	if !ResetCodeMatch(hash, 42, " "+code+" ") {
		t.Fatal("expected match after trim")
	}
	if ResetCodeMatch(hash, 42, "000000") && code != "000000" {
		t.Fatal("expected mismatch")
	}
	if ResetCodeMatch(hash, 99, code) {
		t.Fatal("expected different user mismatch")
	}
}

func TestNormalizeResetCode(t *testing.T) {
	if got := NormalizeResetCode(" 12 34 56 "); got != "123456" {
		t.Fatalf("got %q", got)
	}
}
