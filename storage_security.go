package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"
)

const (
	maximumInstallations     = 250000
	maximumHistoricalReports = 5000000

	maximumDatabaseBytes  int64 = 2 * 1024 * 1024 * 1024
	databaseJournalTarget int64 = 16 * 1024 * 1024
	databaseCacheKiB            = 16384

	maximumDynamicPublicRequests = 16
	apiProcessingTimeout         = 10 * time.Second
)

var errStorageCapacity = errors.New("storage capacity reached")

// Configure a database growth ceiling without truncating or
// deleting existing data. SQLite refuses growth beyond its
// configured maximum page count.
func configureDatabaseStorage(db *sql.DB) error {
	var pageSize, pageCount int64

	if err := db.QueryRow(
		"PRAGMA page_size",
	).Scan(&pageSize); err != nil {
		return err
	}

	if err := db.QueryRow(
		"PRAGMA page_count",
	).Scan(&pageCount); err != nil {
		return err
	}

	if pageSize <= 0 || pageCount < 0 {
		return errors.New("invalid database page configuration")
	}

	maxPages := maximumDatabaseBytes / pageSize

	if pageCount > maxPages {
		return errors.New(
			"existing database exceeds configured storage ceiling",
		)
	}

	var applied int64

	if err := db.QueryRow(
		fmt.Sprintf("PRAGMA max_page_count=%d", maxPages),
	).Scan(&applied); err != nil {
		return err
	}

	if applied != maxPages {
		return errors.New("database growth ceiling not applied")
	}

	settings := []string{
		fmt.Sprintf(
			"PRAGMA journal_size_limit=%d",
			databaseJournalTarget,
		),
		fmt.Sprintf(
			"PRAGMA cache_size=-%d",
			databaseCacheKiB,
		),
		"PRAGMA wal_autocheckpoint=1000",
		"PRAGMA temp_store=FILE",
	}

	for _, statement := range settings {
		if _, err := db.Exec(statement); err != nil {
			return err
		}
	}

	return nil
}

// Maintain transactional row counts. Unlike COUNT(*) on
// every report, this does not require repeatedly scanning
// the entire installation or historical report table.
func migrateStorageAccounting(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	statements := []string{
		`CREATE TABLE IF NOT EXISTS storage_accounting (
            name TEXT PRIMARY KEY,
            total INTEGER NOT NULL CHECK(total >= 0)
        )`,

		`INSERT INTO storage_accounting(name,total)
         SELECT 'installations',COUNT(*) FROM installs WHERE true
         ON CONFLICT(name) DO UPDATE SET total=excluded.total`,

		`INSERT INTO storage_accounting(name,total)
         SELECT 'reports',COUNT(*) FROM reports WHERE true
         ON CONFLICT(name) DO UPDATE SET total=excluded.total`,

		`CREATE TRIGGER IF NOT EXISTS storage_install_insert
         AFTER INSERT ON installs
         BEGIN
             UPDATE storage_accounting
             SET total=total+1
             WHERE name='installations';
         END`,

		`CREATE TRIGGER IF NOT EXISTS storage_install_delete
         AFTER DELETE ON installs
         BEGIN
             UPDATE storage_accounting
             SET total=total-1
             WHERE name='installations';
         END`,

		`CREATE TRIGGER IF NOT EXISTS storage_report_insert
         AFTER INSERT ON reports
         BEGIN
             UPDATE storage_accounting
             SET total=total+1
             WHERE name='reports';
         END`,

		`CREATE TRIGGER IF NOT EXISTS storage_report_delete
         AFTER DELETE ON reports
         BEGIN
             UPDATE storage_accounting
             SET total=total-1
             WHERE name='reports';
         END`,
	}

	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func checkStorageCapacity(
	ctx context.Context,
	tx *sql.Tx,
	name string,
	maximum int64,
) error {
	var total int64

	err := tx.QueryRowContext(
		ctx,
		"SELECT total FROM storage_accounting WHERE name=?",
		name,
	).Scan(&total)

	if err != nil {
		return err
	}

	if total >= maximum {
		return errStorageCapacity
	}

	return nil
}

func enforceStorageCapacity(
	w http.ResponseWriter,
	r *http.Request,
	tx *sql.Tx,
	name string,
	maximum int64,
) bool {
	err := checkStorageCapacity(
		r.Context(),
		tx,
		name,
		maximum,
	)

	if err == nil {
		return true
	}

	if errors.Is(err, errStorageCapacity) {
		w.Header().Set("Retry-After", "3600")
		problem(w, 503, "storage_capacity")
	} else {
		problem(w, 503, "unavailable")
	}

	return false
}

func dynamicPublicRequest(r *http.Request) bool {
	switch r.URL.Path {
	case "/", "/products", "/statistics", "/lookup":
		return true
	default:
		return false
	}
}
