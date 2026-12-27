package dbtest

import (
	"context"
	"crypto/rand"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func Create(t testing.TB) string {
	t.Helper()

	address := os.Getenv("ZEHIN_TEST_DATABASE_URL")
	if address == "" {
		t.Skip("This test needs PostgreSQL. Set ZEHIN_TEST_DATABASE_URL, or run pnpm test.")
	}

	target, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	server, err := pgx.Connect(ctx, address)
	if err != nil {
		t.Fatal(err)
	}

	name := "zehin_test_" + strings.ToLower(rand.Text())
	if _, err := server.Exec(ctx, "create database "+name); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		server.Exec(ctx, "drop database "+name+" with (force)")
		server.Close(ctx)
	})

	target.Path = "/" + name
	return target.String()
}
