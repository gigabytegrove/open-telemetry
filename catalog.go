package main

import (
	"database/sql"
	"net/http"
	"regexp"
	"strings"
)

// Existing database rows are never removed. Only explicitly selected products
// are displayed on public pages or counted in public statistics.
func migrateCatalog(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.Query("PRAGMA table_info(products)")
	if err != nil {
		return err
	}
	cols := map[string]bool{}
	for rows.Next() {
		var cid, notNull, pk int
		var name, typ string
		var def any
		if err = rows.Scan(&cid, &name, &typ, &notNull, &def, &pk); err != nil {
			rows.Close()
			return err
		}
		cols[name] = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if !cols["listed"] {
		if _, err = tx.Exec("ALTER TABLE products ADD COLUMN listed INTEGER NOT NULL DEFAULT 0 CHECK(listed IN (0,1))"); err != nil {
			return err
		}
	}
	if !cols["repository"] {
		if _, err = tx.Exec("ALTER TABLE products ADD COLUMN repository TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
	}
	// These published projects are the only built-in defaults. Existing
	// unlisted products and custom registrations remain in the private database.
	seeds := []struct {
		slug, name, prefix, repository string
		ha, devices                    bool
	}{
		{"tapo-local", "Tapo Local", "TPL", "gigabytegrove/tapo-local", true, true},
		{"monita-ha", "Monita for Home Assistant", "MHA", "gigabytegrove/monita-ha", true, false},
		{"ho-smart-ha", "Ho-Smart-HA", "HSH", "gigabytegrove/hosmart-home-assistant", true, false},
		{"ha-probulator", "HA Probulator", "HAP", "gigabytegrove/ha-probulator", true, false},
		{"monita", "Monita", "MON", "gigabytegrove/monita", false, false},
		{"calden", "Calden", "CAL", "gigabytegrove/calden", false, false},
		{"recipecove", "RecipeCove", "RCP", "gigabytegrove/recipecove", false, false},
		{"npm-improved", "NPM Improved", "NPM", "gigabytegrove/npm-improved", false, false},
	}
	for _, p := range seeds {
		if _, err = tx.Exec("INSERT OR IGNORE INTO products(slug,name,prefix,ha,devices,enabled,listed,repository) VALUES(?,?,?,?,?,0,1,?)", p.slug, p.name, p.prefix, p.ha, p.devices, p.repository); err != nil {
			return err
		}
		if !cols["listed"] {
			if _, err = tx.Exec("UPDATE products SET listed=1 WHERE slug=?", p.slug); err != nil {
				return err
			}
		}
		if !cols["repository"] {
			if _, err = tx.Exec("UPDATE products SET repository=? WHERE slug=? AND repository=''", p.repository, p.slug); err != nil {
				return err
			}
		}
	}
	if _, err = tx.Exec("CREATE UNIQUE INDEX IF NOT EXISTS products_repository_unique ON products(lower(repository)) WHERE repository<>''"); err != nil {
		return err
	}
	return tx.Commit()
}

var repositoryRE = regexp.MustCompile("(?i)^gigabytegrove/[a-z0-9_.-]{1,100}$")

func normalizeRepository(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", true
	}
	raw = strings.TrimPrefix(raw, "https://github.com/")
	raw = strings.TrimSuffix(raw, "/")
	if !repositoryRE.MatchString(raw) || strings.HasSuffix(raw, "/.") || strings.HasSuffix(raw, "/..") {
		return "", false
	}
	return raw, true
}
func (a *app) renderPublicHome(w http.ResponseWriter, p page) {
	var err error
	p.Products, err = a.catalogProducts(true)
	if err != nil {
		http.Error(w, "unavailable", 503)
		return
	}
	a.render(w, "index", p)
}
