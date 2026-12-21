package pusher

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"

	"github.com/lib/pq"
)

type readinessDB struct{ err error }

func (db *readinessDB) Connect(context.Context) (driver.Conn, error) { return db, nil }
func (db *readinessDB) Driver() driver.Driver                        { return nil }
func (db *readinessDB) Close() error                                 { return nil }
func (db *readinessDB) Begin() (driver.Tx, error)                    { return nil, driver.ErrSkip }
func (db *readinessDB) Prepare(string) (driver.Stmt, error)          { return nil, driver.ErrSkip }
func (db *readinessDB) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	return driver.RowsAffected(0), db.err
}

func TestReadyTracksListenerAndDatabase(t *testing.T) {
	ctx := context.Background()
	db := &readinessDB{}
	p := New("", nil)
	p.db = sql.OpenDB(db)
	defer p.db.Close()

	if p.Ready(ctx) {
		t.Fatal("worker is ready before starting")
	}
	p.running.Store(true)
	p.onListenerEvent(pq.ListenerEventConnected, nil)
	if !p.Ready(ctx) {
		t.Fatal("running worker with a connected listener and database should be ready")
	}
	p.onListenerEvent(pq.ListenerEventDisconnected, nil)
	if p.Ready(ctx) {
		t.Fatal("disconnected listener should make the worker unavailable")
	}

	p.onListenerEvent(pq.ListenerEventReconnected, nil)
	db.err = errors.New("database probe failed")
	if p.Ready(ctx) {
		t.Fatal("failed database probe should make the worker unavailable")
	}
	db.err = nil
	if !p.Ready(ctx) {
		t.Fatal("worker should recover its readiness after reconnecting")
	}
	p.running.Store(false)
	if p.Ready(ctx) {
		t.Fatal("stopped worker should not be ready")
	}
}
