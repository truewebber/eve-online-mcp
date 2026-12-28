package pgtest

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/url"
	"os"
	"path"
	"testing"

	"github.com/jackc/pgx/v5"
)

const (
	createDatabaseSQL = "CREATE DATABASE "
	dropDatabaseSQL   = "DROP DATABASE "
	dropDatabaseForce = " WITH (FORCE)"
)

func parseDatabaseURL(tb testing.TB, src string) *url.URL {
	tb.Helper()
	u, err := url.Parse(src)
	if err != nil {
		tb.Fatalf("DATABASE_URL: %v", err)
	}
	if u.Host == "" {
		tb.Fatal("DATABASE_URL must be a URL with a host")
	}

	return u
}

func randomDatabaseName(tb testing.TB) string {
	tb.Helper()
	var id [8]byte
	if _, err := rand.Read(id[:]); err != nil {
		tb.Fatal(err)
	}

	return fmt.Sprintf("eve_mcp_mig_%x", id)
}

func EmptyDatabase(tb testing.TB) string {
	tb.Helper()
	src := os.Getenv("DATABASE_URL")
	if src == "" {
		tb.Skip("DATABASE_URL is unset; run `make postgres` then `make migrate`")
	}

	u := parseDatabaseURL(tb, src)
	name := randomDatabaseName(tb)
	ident := pgx.Identifier{name}.Sanitize()

	ctx := context.Background()
	admin, err := pgx.Connect(ctx, src)
	if err != nil {
		tb.Fatal(err)
	}

	if _, err := admin.Exec(ctx, createDatabaseSQL+ident); err != nil {
		if cerr := admin.Close(ctx); cerr != nil {
			tb.Errorf("close admin: %v", cerr)
		}
		tb.Fatalf("create %s: %v", name, err)
	}

	next := *u
	next.Path = path.Join("/", name)

	tb.Cleanup(func() {
		dropCtx := context.Background()
		if _, err := admin.Exec(dropCtx, dropDatabaseSQL+ident+dropDatabaseForce); err != nil {
			tb.Errorf("drop %s: %v", name, err)
		}
		if err := admin.Close(dropCtx); err != nil {
			tb.Errorf("close admin: %v", err)
		}
	})

	return next.String()
}
