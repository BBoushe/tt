package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateAliasName(t *testing.T) {
	for _, name := range []string{"poms", "deep_wrk", "a-1"} {
		if err := validateAliasName(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"", "toolongname", "Poms", "25", "5m", "po ms"} {
		if validateAliasName(name) == nil {
			t.Errorf("%q accepted", name)
		}
	}
}

func TestSaveTimerAliasRoundTripsSorted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aliases")
	if replaced, err := saveTimerAlias(path, "zz", 5*time.Minute); err != nil || replaced {
		t.Fatal(replaced, err)
	}
	if _, err := saveTimerAlias(path, "poms", 25*time.Minute); err != nil {
		t.Fatal(err)
	}
	text, _ := os.ReadFile(path)
	if string(text) != "poms = 25m\nzz = 5m\n" {
		t.Fatalf("got %q", text)
	}
	if replaced, err := saveTimerAlias(path, "poms", 30*time.Minute); err != nil || !replaced {
		t.Fatal(replaced, err)
	}
	aliases, err := loadTimerAliases(path)
	if err != nil || aliases["poms"] != 30*time.Minute || aliases["zz"] != 5*time.Minute {
		t.Fatalf("got %v, %v", aliases, err)
	}
}

func TestLoadTimerAliasesBadValueNamesLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aliases")
	os.WriteFile(path, []byte("poms = soon\n"), 0o600)
	if _, err := loadTimerAliases(path); err == nil || !strings.Contains(err.Error(), "line 1") {
		t.Fatalf("got %v", err)
	}
}
