package matchrun

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"syscall"
	"time"

	"github.com/lib/pq"
)

// PingTimeout is how long OpenDB waits for the database to answer: a host
// that drops the connection would otherwise hold the command for the
// system's own TCP timeout.
const PingTimeout = 15 * time.Second

// OpenDB opens the PostgreSQL database dsn names and checks it answers
// within PingTimeout. Its errors never carry the driver's text, which can
// quote the connection string, or one token of it, and so the password: a
// string the driver cannot parse (or an empty one, which the driver would
// fill from the environment) and a database that does not answer each have
// one fixed message naming env, the variable dsn was read from.
func OpenDB(env, dsn string) (*sql.DB, error) {
	invalid := errors.New(env + " is not a valid connection string")
	if dsn == "" {
		return nil, invalid
	}
	connector, err := pq.NewConnector(dsn)
	if err != nil {
		return nil, invalid
	}
	db := sql.OpenDB(connector)
	ctx, cancel := context.WithTimeout(context.Background(), PingTimeout)
	defer cancel()
	err = db.PingContext(ctx)
	if err != nil {
		_ = db.Close()
		return nil, errors.New("cannot connect to the database named by " + env)
	}
	return db, nil
}

// NotifyFunc is signal.NotifyContext's shape, so tests can stand in for it.
type NotifyFunc func(context.Context, ...os.Signal) (context.Context, context.CancelFunc)

// NotifyContext answers a context an interrupt or SIGTERM cancels, and the
// function that stops listening. The first signal also stops listening: a
// save or prune runs under context.WithoutCancel, so one that hangs would
// otherwise outlive every later signal, which NotifyContext keeps swallowing
// until stop runs. With the default handling back, a second signal kills
// the process.
func NotifyContext(parent context.Context, notify NotifyFunc) (context.Context, context.CancelFunc) {
	ctx, stop := notify(parent, os.Interrupt, syscall.SIGTERM)
	context.AfterFunc(ctx, stop)
	return ctx, stop
}
