// Package dbtest gives each test its own migrated Postgres database.
package dbtest

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/url"
	"os"
	"testing"

	"campaign-composer/internal/db"

	"github.com/jackc/pgx/v5/pgxpool"
)

// New creates an empty, migrated database and drops it after the test. It skips
// the test when TEST_DATABASE_URL is unset; `make test` always sets it.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return NewAt(t, "")
}

// NewAt is New for a database that stopped at an older migration, such as "002".
func NewAt(t *testing.T, last string) *pgxpool.Pool {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL is not set; run `make test`")
	}
	ctx := context.Background()
	admin, err := db.Open(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("test_%d", rand.Uint64())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	pool, err := db.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
		admin.Close()
	})
	if err := db.MigrateTo(ctx, pool, last); err != nil {
		t.Fatal(err)
	}
	return pool
}

// User inserts one user and returns its id.
func User(t *testing.T, pool *pgxpool.Pool, name, city string, sms, email bool) int64 {
	t.Helper()
	var id int64
	n := rand.Uint32()
	err := pool.QueryRow(context.Background(), `
		INSERT INTO users (first_name, last_name, email, phone, city, gender, birth_date, sms_consent, email_consent)
		VALUES ($1, 'Test', $2, $3, $4, 'female', CURRENT_DATE - INTERVAL '30 years', $5, $6) RETURNING id`,
		name, fmt.Sprintf("u%d@example.com", n), fmt.Sprintf("+9%d", n), city, sms, email).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
