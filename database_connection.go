package main

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
)

// databaseConnectionDSN applies connection-local security settings
// whenever database/sql opens a new physical SQLite connection.
func databaseConnectionDSN(path string, maxPages int64) (string, error) {
	if path == "" || maxPages <= 0 {
		return "", errors.New("invalid database connection configuration")
	}

	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}

	u := url.URL{
		Scheme: "file",
		Path:   filepath.ToSlash(absolute),
	}

	q := u.Query()
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "foreign_keys(ON)")
	q.Add("_pragma", "secure_delete(ON)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "temp_store(FILE)")
	q.Add("_pragma", "wal_autocheckpoint(1000)")
	q.Add("_pragma", fmt.Sprintf(
		"journal_size_limit(%d)",
		databaseJournalTarget,
	))
	q.Add("_pragma", fmt.Sprintf(
		"cache_size(-%d)",
		databaseCacheKiB,
	))
	q.Add("_pragma", fmt.Sprintf(
		"max_page_count(%d)",
		maxPages,
	))

	u.RawQuery = q.Encode()

	return u.String(), nil
}

// openProtectedDatabase determines the existing database page size
// before opening the application connection pool. This preserves the
// byte-based storage ceiling for databases with different page sizes.
func openProtectedDatabase(path string) (*sql.DB, error) {
	if path == "" {
		return nil, errors.New("database path is required")
	}

	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}

	u := url.URL{
		Scheme: "file",
		Path:   filepath.ToSlash(absolute),
	}

	q := u.Query()
	q.Add("_pragma", "busy_timeout(5000)")
	u.RawQuery = q.Encode()

	probe, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}

	probe.SetMaxOpenConns(1)
	probe.SetMaxIdleConns(1)

	var pageSize, pageCount int64

	err = probe.QueryRow(
		"PRAGMA page_size",
	).Scan(&pageSize)

	if err == nil {
		err = probe.QueryRow(
			"PRAGMA page_count",
		).Scan(&pageCount)
	}

	closeErr := probe.Close()

	if err != nil {
		return nil, err
	}

	if closeErr != nil {
		return nil, closeErr
	}

	if pageSize <= 0 || pageCount < 0 {
		return nil, errors.New("invalid database page configuration")
	}

	maxPages := maximumDatabaseBytes / pageSize

	if maxPages <= 0 || pageCount > maxPages {
		return nil, errors.New(
			"existing database exceeds configured storage ceiling",
		)
	}

	dsn, err := databaseConnectionDSN(absolute, maxPages)
	if err != nil {
		return nil, err
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err = db.Ping(); err != nil {
		db.Close()
		return nil, err
	}

	if err = configureDatabaseStorage(db); err != nil {
		db.Close()
		return nil, err
	}

	return db, nil
}
