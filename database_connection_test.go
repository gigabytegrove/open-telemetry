package main

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

func assertProtectedConnection(
	t *testing.T,
	db *sql.DB,
) {
	t.Helper()

	var pageSize int64

	if err := db.QueryRow(
		"PRAGMA page_size",
	).Scan(&pageSize); err != nil {
		t.Fatal(err)
	}

	if pageSize <= 0 {
		t.Fatal("invalid SQLite page size")
	}

	expected := map[string]int64{
		"foreign_keys":       1,
		"secure_delete":      1,
		"busy_timeout":       5000,
		"temp_store":         1,
		"wal_autocheckpoint": 1000,
		"journal_size_limit": databaseJournalTarget,
		"cache_size":         -databaseCacheKiB,
		"max_page_count":     maximumDatabaseBytes / pageSize,
	}

	for name, want := range expected {
		var got int64

		if err := db.QueryRow(
			"PRAGMA " + name,
		).Scan(&got); err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if got != want {
			t.Errorf(
				"%s: got %d, want %d",
				name,
				got,
				want,
			)
		}
	}

	var journal string

	if err := db.QueryRow(
		"PRAGMA journal_mode",
	).Scan(&journal); err != nil {
		t.Fatal(err)
	}

	if strings.ToLower(journal) != "wal" {
		t.Fatalf("unexpected journal mode: %s", journal)
	}
}

func TestProtectedDatabaseConnection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "telemetry.db")

	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	assertProtectedConnection(t, db)
}

func TestProtectedDatabaseConnectionReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "telemetry.db")

	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	assertProtectedConnection(t, db)

	for attempt := 0; attempt < 3; attempt++ {
		before := db.Stats().MaxIdleClosed

		// Closing all idle connections forces the next
		// operation to establish a new physical connection.
		db.SetMaxIdleConns(0)
		db.SetMaxIdleConns(1)

		if db.Stats().MaxIdleClosed <= before {
			t.Fatal("physical connection was not replaced")
		}

		assertProtectedConnection(t, db)
	}
}

func TestProtectedDatabaseForeignKeysAfterReplacement(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "telemetry.db")

	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	db.SetMaxIdleConns(0)
	db.SetMaxIdleConns(1)

	ctx := context.Background()

	if _, err := db.ExecContext(ctx, `
		CREATE TABLE connection_test_parent (
			id INTEGER PRIMARY KEY
		)
	`); err != nil {
		t.Fatal(err)
	}

	if _, err := db.ExecContext(ctx, `
		CREATE TABLE connection_test_child (
			parent_id INTEGER NOT NULL
			REFERENCES connection_test_parent(id)
		)
	`); err != nil {
		t.Fatal(err)
	}

	_, err = db.ExecContext(ctx, `
		INSERT INTO connection_test_child(parent_id)
		VALUES (999)
	`)

	if err == nil {
		t.Fatal("foreign key violation was accepted")
	}

	if !strings.Contains(
		strings.ToLower(err.Error()),
		"foreign key",
	) {
		t.Fatalf("unexpected database error: %v", err)
	}
}

func TestProtectedDatabaseSpecialCharactersInPath(
	t *testing.T,
) {
	path := filepath.Join(
		t.TempDir(),
		"telemetry ?#& data.db",
	)

	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	assertProtectedConnection(t, db)
}

func TestProtectedDatabaseAlternatePageSize(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "telemetry.db")

	initial, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = initial.Exec(
		"PRAGMA page_size=8192",
	); err != nil {
		initial.Close()
		t.Fatal(err)
	}

	if _, err = initial.Exec(
		"CREATE TABLE initial_page_test(id INTEGER)",
	); err != nil {
		initial.Close()
		t.Fatal(err)
	}

	if err = initial.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	var pageSize int64

	if err = db.QueryRow(
		"PRAGMA page_size",
	).Scan(&pageSize); err != nil {
		t.Fatal(err)
	}

	if pageSize != 8192 {
		t.Fatalf("unexpected page size: %d", pageSize)
	}

	assertProtectedConnection(t, db)

	db.SetMaxIdleConns(0)
	db.SetMaxIdleConns(1)

	assertProtectedConnection(t, db)
}

func TestDatabaseConnectionInvalidConfiguration(
	t *testing.T,
) {
	if _, err := databaseConnectionDSN("", 100); err == nil {
		t.Fatal("empty database path accepted")
	}

	if _, err := databaseConnectionDSN(
		"telemetry.db",
		0,
	); err == nil {
		t.Fatal("invalid page ceiling accepted")
	}
}
