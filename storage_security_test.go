package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestDatabaseStorageCeiling(t *testing.T) {
	db, err := openDB(filepath.Join(t.TempDir(), "storage.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var pageSize, maxPages, journalLimit int64

	for _, query := range []struct {
		statement   string
		destination *int64
	}{
		{"PRAGMA page_size", &pageSize},
		{"PRAGMA max_page_count", &maxPages},
		{"PRAGMA journal_size_limit", &journalLimit},
	} {
		if err := db.QueryRow(query.statement).
			Scan(query.destination); err != nil {
			t.Fatal(err)
		}
	}

	if pageSize <= 0 || maxPages <= 0 {
		t.Fatal("invalid database page configuration")
	}

	if maxPages != maximumDatabaseBytes/pageSize {
		t.Fatalf(
			"incorrect database ceiling: %d pages of %d bytes",
			maxPages, pageSize,
		)
	}

	if journalLimit != databaseJournalTarget {
		t.Fatal("journal retention target not applied")
	}
}

func storageCount(t *testing.T, db *sql.DB, name string) int64 {
	t.Helper()

	var count int64

	if err := db.QueryRow(
		"SELECT total FROM storage_accounting WHERE name=?",
		name,
	).Scan(&count); err != nil {
		t.Fatal(err)
	}

	return count
}

func TestStorageAccountingLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accounting.db")

	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		db.Close()
	}()

	if storageCount(t, db, "installations") != 0 ||
		storageCount(t, db, "reports") != 0 {
		t.Fatal("unexpected initial accounting")
	}

	// Create an isolated test product rather than assuming
	// that openDB has populated the product registry.
	if _, err := db.Exec(
		`INSERT INTO products
         (slug,name,prefix,ha,devices,enabled)
         VALUES(?,?,?,?,?,?)`,
		"storage-test",
		"Storage Test",
		"STG",
		0,
		0,
		1,
	); err != nil {
		t.Fatal(err)
	}

	id := "STG-550e8400-e29b-41d4-a716-446655440000"
	now := time.Now().Unix()

	if _, err := db.Exec(
		"INSERT INTO installs VALUES(?,?,?,?,?,?,?)",
		id, "storage-test", make([]byte, 32),
		"1.0.0", "", now, "",
	); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(
		"INSERT INTO reports VALUES(?,?,?,?)",
		id, now, "1.0.0", "",
	); err != nil {
		t.Fatal(err)
	}

	if storageCount(t, db, "installations") != 1 ||
		storageCount(t, db, "reports") != 1 {
		t.Fatal("insert accounting failed")
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := tx.Exec(
		"DELETE FROM installs WHERE id=?",
		id,
	); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}

	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}

	if storageCount(t, db, "installations") != 1 ||
		storageCount(t, db, "reports") != 1 {
		t.Fatal("rollback changed accounting")
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db, err = openDB(path)
	if err != nil {
		t.Fatal(err)
	}

	if storageCount(t, db, "installations") != 1 ||
		storageCount(t, db, "reports") != 1 {
		t.Fatal("restart accounting failed")
	}

	if _, err := db.Exec(
		"DELETE FROM installs WHERE id=?",
		id,
	); err != nil {
		t.Fatal(err)
	}

	if storageCount(t, db, "installations") != 0 ||
		storageCount(t, db, "reports") != 0 {
		t.Fatal("cascade deletion accounting failed")
	}
}

func TestStorageCapacityEnforcement(t *testing.T) {
	db, err := openDB(filepath.Join(t.TempDir(), "capacity.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()

	for _, tt := range []struct {
		name  string
		limit int64
	}{
		{"installations", maximumInstallations},
		{"reports", maximumHistoricalReports},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()

			if _, err := tx.Exec(
				"UPDATE storage_accounting SET total=? WHERE name=?",
				tt.limit-1, tt.name,
			); err != nil {
				t.Fatal(err)
			}

			if err := checkStorageCapacity(
				ctx, tx, tt.name, tt.limit,
			); err != nil {
				t.Fatalf("below capacity rejected: %v", err)
			}

			if _, err := tx.Exec(
				"UPDATE storage_accounting SET total=? WHERE name=?",
				tt.limit, tt.name,
			); err != nil {
				t.Fatal(err)
			}

			if err := checkStorageCapacity(
				ctx, tx, tt.name, tt.limit,
			); !errors.Is(err, errStorageCapacity) {
				t.Fatalf("capacity not enforced: %v", err)
			}

			r := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/reports",
				nil,
			)

			w := httptest.NewRecorder()

			if enforceStorageCapacity(
				w, r, tx, tt.name, tt.limit,
			) {
				t.Fatal("HTTP capacity enforcement accepted request")
			}

			if w.Code != http.StatusServiceUnavailable {
				t.Fatalf("unexpected HTTP status: %d", w.Code)
			}

			if w.Header().Get("Retry-After") != "3600" {
				t.Fatal("missing capacity retry guidance")
			}
		})
	}
}

func TestStorageAccountingMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "migration.db")

	db, err := openDB(path)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(
		`INSERT INTO products
         (slug,name,prefix,ha,devices,enabled)
         VALUES(?,?,?,?,?,?)`,
		"migration-test",
		"Migration Test",
		"MGT",
		0,
		0,
		1,
	); err != nil {
		db.Close()
		t.Fatal(err)
	}

	id := "MGT-550e8400-e29b-41d4-a716-446655440000"
	now := time.Now().Unix()

	if _, err := db.Exec(
		"INSERT INTO installs VALUES(?,?,?,?,?,?,?)",
		id, "migration-test", make([]byte, 32),
		"1.0.0", "", now, "",
	); err != nil {
		db.Close()
		t.Fatal(err)
	}

	if _, err := db.Exec(
		"INSERT INTO reports VALUES(?,?,?,?)",
		id, now, "1.0.0", "",
	); err != nil {
		db.Close()
		t.Fatal(err)
	}

	// Simulate a pre-accounting database.
	for _, statement := range []string{
		"DROP TRIGGER storage_install_insert",
		"DROP TRIGGER storage_install_delete",
		"DROP TRIGGER storage_report_insert",
		"DROP TRIGGER storage_report_delete",
		"DROP TABLE storage_accounting",
	} {
		if _, err := db.Exec(statement); err != nil {
			db.Close()
			t.Fatal(err)
		}
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db, err = openDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if storageCount(t, db, "installations") != 1 ||
		storageCount(t, db, "reports") != 1 {
		t.Fatal("existing records not accounted for")
	}

	var integrity string

	if err := db.QueryRow(
		"PRAGMA integrity_check",
	).Scan(&integrity); err != nil {
		t.Fatal(err)
	}

	if integrity != "ok" {
		t.Fatalf("database integrity failure: %s", integrity)
	}
}

func TestDynamicPublicRequestClassification(t *testing.T) {
	for _, tt := range []struct {
		path    string
		dynamic bool
	}{
		{"/", true},
		{"/products", true},
		{"/statistics", true},
		{"/lookup", true},
		{"/privacy", false},
		{"/site.css", false},
		{"/healthz", false},
		{"/admin", false},
		{"/api/v1/reports", false},
	} {
		r := httptest.NewRequest(http.MethodGet, tt.path, nil)

		if dynamicPublicRequest(r) != tt.dynamic {
			t.Fatalf("incorrect classification: %s", tt.path)
		}
	}
}
