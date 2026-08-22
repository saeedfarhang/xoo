package main

import "testing"

func TestEnvFlag(t *testing.T) {
	t.Setenv("ENABLE_BOT", "")
	if v, set := envFlag("ENABLE_BOT"); v || set {
		t.Fatalf("empty: got %v %v", v, set)
	}
	t.Setenv("ENABLE_BOT", "true")
	if v, set := envFlag("ENABLE_BOT"); !v || !set {
		t.Fatalf("true: got %v %v", v, set)
	}
	t.Setenv("ENABLE_BOT", "0")
	if v, set := envFlag("ENABLE_BOT"); v || !set {
		t.Fatalf("0: got %v %v", v, set)
	}
	t.Setenv("DEV_MODE", "yes")
	if !envTruthy("DEV_MODE") {
		t.Fatal("yes should be truthy")
	}
	t.Setenv("DEV_MODE", "")
	if envTruthy("DEV_MODE") {
		t.Fatal("empty should not be truthy")
	}
}
