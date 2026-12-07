package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateAliasName(t *testing.T) {
	for _, name := range []string{"poms", "deep_wrk", "a-1", "-5", "15min", "15m", "1h"} {
		if err := validateAliasName(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"", "toolongname", "Poms", "po ms"} {
		if validateAliasName(name) == nil {
			t.Errorf("%q accepted", name)
		}
	}
}

func TestValidateAliasNameRejectsOnlyDigits(t *testing.T) {
	err := validateAliasName("25")
	if err == nil || err.Error() != `alias name "25" can't be only digits` {
		t.Fatal(err)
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

func TestValidateAliasNameRejectsReservedAll(t *testing.T) {
	if err := validateAliasName("all"); err == nil || err.Error() != `alias name "all" is reserved (tt rm all removes every alias)` {
		t.Fatal(err)
	}
}

func TestRemoveTimerAliases(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aliases")
	saveTimerAlias(path, "poms", 25*time.Minute)
	saveTimerAlias(path, "tea", 5*time.Minute)
	saveTimerAlias(path, "zz", time.Hour)

	removed, err := removeTimerAliases(path, "tea")
	if err != nil || len(removed) != 1 || removed["tea"] != 5*time.Minute {
		t.Fatalf("got %v, %v", removed, err)
	}
	if text, _ := os.ReadFile(path); string(text) != "poms = 25m\nzz = 1h\n" {
		t.Fatalf("got %q", text)
	}
	if _, err := removeTimerAliases(path, "tea"); err == nil || !strings.Contains(err.Error(), `unknown alias "tea" (saved: poms, zz)`) {
		t.Fatalf("got %v", err)
	}
	removed, err = removeTimerAliases(path, "all")
	if err != nil || len(removed) != 2 {
		t.Fatalf("got %v, %v", removed, err)
	}
	if aliases, err := loadTimerAliases(path); err != nil || len(aliases) != 0 {
		t.Fatalf("got %v, %v", aliases, err)
	}
}
