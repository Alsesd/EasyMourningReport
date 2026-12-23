package web

import (
	"context"
	"database/sql"
	"testing"
)

func TestRevocationSurvivesADisconnect(t *testing.T) {
	e := newEnv(t, nil)
	a := &App{Deps: e.depsForTest()}
	tx, err := e.st.W.Begin()
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := startSession(tx, e.userIDTx(tx, "boss"), e.now, sessionMeta{})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	a.revokeSession(gone, token)
	if _, ok := a.sessionUser(context.Background(), token); ok {
		t.Fatal("hanging up kept the copied session alive")
	}
}

func (e *env) userIDTx(tx *sql.Tx, login string) (id int64) {
	e.t.Helper()
	if err := tx.QueryRow("SELECT id FROM users WHERE login = ?", login).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}
