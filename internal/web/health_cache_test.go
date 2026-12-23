package web

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"legkyi/internal/store"
)

func TestHealthPollUsesTheCachedIntegrityVerdict(t *testing.T) {
	e := newEnv(t, nil)
	a := &App{Deps: e.depsForTest()}
	a.cache.integrity = &integrityVerdict{Verdict: "cached", CheckedAt: time.Now()}
	if h := a.healthDTO(); h.Integrity != "cached" || h.DatabaseOK {
		t.Fatalf("the health poll read the whole database again: %+v", h)
	}
	a.integrity(true) // «Перевірити»
	if h := a.healthDTO(); h.Integrity != "ok" || !h.DatabaseOK {
		t.Fatalf("%+v", h)
	}
}

func TestIntegrityCheckThatCouldNotRunIsNotCached(t *testing.T) {
	e := newEnv(t, nil)
	a := &App{Deps: e.depsForTest()}
	broken := sql.OpenDB(brokenDB{})
	defer broken.Close()
	a.Store = &store.Store{R: broken}
	if v := a.integrity(false); v.Verdict == "ok" {
		t.Fatal(v)
	}
	a.Store = e.st
	if v := a.integrity(false); v.Verdict != "ok" {
		t.Fatalf("a passing fault stayed on the page: %+v", v)
	}
	// Nor may an older "ok" come back after a check that failed.
	a.Store = &store.Store{R: broken}
	a.integrity(true)
	if v := a.integrity(false); v.Verdict == "ok" {
		t.Fatal("the verdict from before the failed check was shown again")
	}
}

func TestTableCountsOfACancelledRequestAreNotCached(t *testing.T) {
	e := newEnv(t, nil)
	a := &App{Deps: e.depsForTest()}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	a.tableCounts(gone)
	if n := a.tableCounts(context.Background()); len(n) != len(countedTables) || n["users"] != 1 {
		t.Fatalf("%v", n)
	}
	if a.cache.counts == nil {
		t.Fatal("a complete count must be cached")
	}
}
