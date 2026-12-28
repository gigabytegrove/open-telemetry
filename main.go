package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	_ "modernc.org/sqlite"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/* templates/*
var assets embed.FS

const version = "0.1.5"
const day = 24 * time.Hour

var slugRE = regexp.MustCompile("^[a-z][a-z0-9-]{1,39}$")
var prefixRE = regexp.MustCompile("^[A-Z][A-Z0-9]{1,11}$")
var idRE = regexp.MustCompile("^[A-Z][A-Z0-9]{1,11}-[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")
var versionRE = regexp.MustCompile("^[0-9][0-9A-Za-z.+_-]{0,63}$")
var modelRE = regexp.MustCompile("^[A-Z0-9][A-Z0-9-]{0,31}$")

type product struct {
	Slug, Name, Prefix           string
	HA, Devices, Enabled, Listed bool
	Repository                   string
}
type report struct {
	Product string   `json:"product"`
	Version string   `json:"version"`
	ID      string   `json:"installation_id"`
	HA      string   `json:"home_assistant_version,omitempty"`
	Devices *devices `json:"device_statistics,omitempty"`
}
type devices struct {
	Total  int            `json:"total_devices"`
	Models map[string]int `json:"models,omitempty"`
}
type record struct {
	Product string `json:"product"`
	Version string `json:"version"`
	ID      string `json:"installation_id"`
	Contact string `json:"last_contact"`
	HA      string `json:"home_assistant_version,omitempty"`
}
type view struct {
	ID      string   `json:"installation_id"`
	History []record `json:"history"`
	Devices *devices `json:"latest_device_statistics,omitempty"`
}
type stat struct {
	Product, Version string
	Count            int
}
type page struct {
	TOTPEnabled                                   bool
	TOTPSecret                                    string
	TOTPURI                                       string
	RecoveryCodes                                 []string
	RecoveryRemaining                             int
	Title, Current, Error, Notice, ID, JSON, CSRF string
	Products                                      []product
	View                                          *view
	Stats                                         []stat
	Active, Week, Today, Total                    int
	Devices                                       []stat
	Public                                        bool
	Version                                       string
	Retention                                     int
	Repositories                                  []repoChoice
	ImportID                                      string
}
type app struct {
	db              *sql.DB
	tmpl            *template.Template
	password        adminCredential
	passwordFile    string
	passwordMu      sync.Mutex
	sessionMu       sync.Mutex
	sessions        map[[32]byte]adminSession
	loginChallenges map[[32]byte]loginChallenge
	authFailures    int
	authWindow      time.Time
	csrf            string
	retention       int
	public          bool
	mu              sync.Mutex
	budget          int
	window          time.Time
	repoMu          sync.Mutex
	repoImport      importSnapshot
	githubClient    *http.Client
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func secret() string {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func openDB(path string) (*sql.DB, error) {
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if e = configureDatabaseStorage(db); e != nil {
		db.Close()
		return nil, e
	}
	for _, q := range []string{"PRAGMA journal_mode=WAL", "PRAGMA foreign_keys=ON", "PRAGMA busy_timeout=5000", "PRAGMA secure_delete=ON", `CREATE TABLE IF NOT EXISTS products(slug TEXT PRIMARY KEY,name TEXT NOT NULL,prefix TEXT NOT NULL UNIQUE,ha INTEGER NOT NULL,devices INTEGER NOT NULL,enabled INTEGER NOT NULL DEFAULT 0)`, `CREATE TABLE IF NOT EXISTS installs(id TEXT PRIMARY KEY,product TEXT NOT NULL REFERENCES products(slug),key_hash BLOB NOT NULL,version TEXT NOT NULL,ha TEXT NOT NULL,last_contact INTEGER NOT NULL,devices TEXT NOT NULL DEFAULT '')`, `CREATE TABLE IF NOT EXISTS reports(id TEXT NOT NULL REFERENCES installs(id) ON DELETE CASCADE,contact INTEGER NOT NULL,version TEXT NOT NULL,ha TEXT NOT NULL,PRIMARY KEY(id,contact))`, `CREATE INDEX IF NOT EXISTS reports_contact ON reports(contact)`, `CREATE INDEX IF NOT EXISTS installs_contact ON installs(last_contact)`} {
		if _, e = db.Exec(q); e != nil {
			db.Close()
			return nil, e
		}
	}
	if e = migrateCatalog(db); e != nil {
		db.Close()
		return nil, e
	}
	if e = migrateTOTP(db); e != nil {
		db.Close()
		return nil, e
	}
	if e = migrateStorageAccounting(db); e != nil {
		db.Close()
		return nil, e
	}

	return db, nil
}
func newApp(db *sql.DB, password string, retention int, public bool) (*app, error) {
	t, e := template.ParseFS(assets, "templates/*.html")
	if e != nil {
		return nil, e
	}
	credential, e := parseAdminCredential(password)
	if e != nil {
		return nil, e
	}
	return &app{db: db, tmpl: t, password: credential, csrf: secret(), retention: retention, public: public}, nil
}
func (a *app) limit() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if time.Since(a.window) >= time.Minute {
		a.window = time.Now()
		a.budget = 0
	}
	a.budget++
	return a.budget <= 6000
}
func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	apiSlots := make(chan struct{}, maximumConcurrentAPIRequests)
	publicSlots := make(chan struct{}, maximumDynamicPublicRequests)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if a.db.PingContext(r.Context()) != nil {
			http.Error(w, "unavailable", 503)
			return
		}
		w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("POST /api/v1/reports", a.accept)
	mux.HandleFunc("DELETE /api/v1/installations", a.remove)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		a.renderPublicHome(w, page{Title: "Your installation. Your records.", Current: "home"})
	})
	mux.HandleFunc("POST /lookup", a.lookup)
	mux.HandleFunc("GET /products", a.productsPage)
	mux.HandleFunc("GET /statistics", a.statsPage)
	mux.HandleFunc("GET /admin", a.admin)
	mux.HandleFunc("GET /admin/products", a.admin)
	mux.HandleFunc("GET /admin/products/register", a.admin)
	mux.HandleFunc("GET /admin/statistics", a.admin)
	mux.HandleFunc("GET /admin/devices", a.admin)
	mux.HandleFunc("GET /admin/login", a.loginPage)
	mux.HandleFunc("POST /admin/login", a.login)
	mux.HandleFunc("POST /admin/logout", a.logout)
	mux.HandleFunc("GET /admin/security", a.securityPage)
	mux.HandleFunc("POST /admin/security", a.securityAction)
	mux.HandleFunc("POST /admin/products", a.adminProduct)
	mux.HandleFunc("GET /admin/repositories", a.repositoryPage)
	mux.HandleFunc("POST /admin/repositories/discover", a.discoverRepositories)
	mux.HandleFunc("POST /admin/repositories/import", a.importRepositories)
	mux.HandleFunc("GET /admin/password", a.passwordSettings)
	mux.HandleFunc("POST /admin/password", a.changePassword)
	for _, name := range []string{"privacy", "faq", "protocol", "transparency"} {
		name := name
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, r *http.Request) {
			a.render(w, name, page{Title: map[string]string{"privacy": "Privacy and retention", "faq": "Frequently asked questions", "protocol": "Reporting specification", "transparency": "Transparency commitments"}[name], Current: name})
		})
	}
	web, _ := fs.Sub(assets, "web")
	for _, name := range []string{"site.css", "workspace.js", "logo.svg", "favicon.png"} {
		name := name
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, web, name) })
	}
	// Retain old informational site links.
	for _, name := range []string{"index", "privacy", "faq", "protocol", "products"} {
		name := name
		mux.HandleFunc("GET /"+name+".html", func(w http.ResponseWriter, r *http.Request) {
			target := "/" + name
			if name == "index" {
				target = "/"
			}
			http.Redirect(w, r, target, 301)
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'self'; script-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("Cache-Control", "no-store")
		if strings.HasPrefix(r.URL.Path, "/admin") || r.URL.Path == "/lookup" || strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		}
		if !a.limit() {
			w.Header().Set("Retry-After", "60")
			http.Error(w, "rate limit exceeded", 429)
			return
		}
		if rejectCrossSiteMutation(r) {
			http.Error(w, "Cross-site request rejected.", 403)
			return
		}

		if dynamicPublicRequest(r) {
			select {
			case publicSlots <- struct{}{}:
				defer func() { <-publicSlots }()
			default:
				w.Header().Set("Retry-After", "5")
				http.Error(w, "Temporarily unavailable.", 503)
				return
			}
		}

		if strings.HasPrefix(r.URL.Path, "/api/") {
			ctx, cancel := context.WithTimeout(
				r.Context(), apiProcessingTimeout,
			)
			defer cancel()
			r = r.WithContext(ctx)
			select {
			case apiSlots <- struct{}{}:
				defer func() { <-apiSlots }()
			default:
				w.Header().Set("Retry-After", "5")
				problem(w, 503, "temporarily_unavailable")
				return
			}
		}

		mux.ServeHTTP(w, r)
	})
}
func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func problem(w http.ResponseWriter, status int, code string) {
	respond(w, status, map[string]string{"error": code})
}
func readJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	return strictJSON(w, r, target)
}
func token(r *http.Request) ([32]byte, bool) {
	headers := r.Header.Values("Authorization")

	if len(headers) != 1 ||
		!strings.HasPrefix(headers[0], "Bearer ") {
		return [32]byte{}, false
	}

	encoded := strings.TrimPrefix(headers[0], "Bearer ")

	if len(encoded) != 43 {
		return [32]byte{}, false
	}

	decoded, err := base64.RawURLEncoding.Strict().DecodeString(encoded)

	if err != nil ||
		len(decoded) != 32 ||
		base64.RawURLEncoding.EncodeToString(decoded) != encoded {
		return [32]byte{}, false
	}

	return sha256.Sum256(decoded), true
}
func (a *app) accept(w http.ResponseWriter, r *http.Request) {
	key, ok := token(r)
	if !ok {
		problem(w, 401, "invalid_write_token")
		return
	}
	var x report
	if !readJSON(w, r, &x) {
		return
	}
	if !slugRE.MatchString(x.Product) || !idRE.MatchString(x.ID) || !versionRE.MatchString(x.Version) {
		problem(w, 400, "invalid_report")
		return
	}
	tx, e := a.db.BeginTx(r.Context(), nil)
	if e != nil {
		problem(w, 503, "unavailable")
		return
	}
	defer tx.Rollback()
	var p product
	e = tx.QueryRowContext(r.Context(), "SELECT slug,name,prefix,ha,devices,enabled FROM products WHERE slug=?", x.Product).Scan(&p.Slug, &p.Name, &p.Prefix, &p.HA, &p.Devices, &p.Enabled)
	if errors.Is(e, sql.ErrNoRows) {
		problem(w, 400, "unknown_product")
		return
	}
	if e != nil {
		problem(w, 503, "unavailable")
		return
	}
	if !p.Enabled {
		problem(w, 503, "reporting_not_enabled")
		return
	}
	if !strings.HasPrefix(x.ID, p.Prefix+"-") || (p.HA && !versionRE.MatchString(x.HA)) || (!p.HA && x.HA != "") {
		problem(w, 400, "invalid_product_fields")
		return
	}
	optional := ""
	if x.Devices != nil {
		if !p.Devices || x.Devices.Total < 0 || x.Devices.Total > 100000 || len(x.Devices.Models) > 256 {
			problem(w, 400, "invalid_device_statistics")
			return
		}
		sum := 0
		for m, c := range x.Devices.Models {
			if !modelRE.MatchString(m) || c < 1 || c > 100000 {
				problem(w, 400, "invalid_model_statistics")
				return
			}
			sum += c
		}
		if len(x.Devices.Models) > 0 && sum != x.Devices.Total {
			problem(w, 400, "model_counts_must_match_total")
			return
		}
		b, _ := json.Marshal(x.Devices)
		optional = string(b)
	}
	var oldKey []byte
	var oldProduct, oldVersion, oldHA, oldOptional string
	var last int64
	e = tx.QueryRowContext(r.Context(), "SELECT key_hash,product,version,ha,last_contact,devices FROM installs WHERE id=?", x.ID).Scan(&oldKey, &oldProduct, &oldVersion, &oldHA, &last, &oldOptional)
	now := time.Now().UTC().Unix()
	if errors.Is(e, sql.ErrNoRows) {
		// Bounded enrollment to limit unauthenticated storage abuse.
		if !enforceStorageCapacity(
			w, r, tx, "installations", maximumInstallations,
		) {
			return
		}

		var recent int
		if e = tx.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM installs WHERE last_contact>=?", now-60).Scan(&recent); e != nil || recent >= 1000 {
			problem(w, 429, "registration_capacity")
			return
		}
		_, e = tx.ExecContext(r.Context(), "INSERT INTO installs VALUES(?,?,?,?,?,?,?)", x.ID, x.Product, key[:], x.Version, x.HA, now, optional)
	} else if e == nil {
		if subtle.ConstantTimeCompare(key[:], oldKey) != 1 || oldProduct != x.Product {
			problem(w, 403, "installation_authentication_failed")
			return
		}
		if now-last < 3600 && x.Version == oldVersion && x.HA == oldHA && optional == oldOptional {
			respond(w, 200, map[string]any{"accepted": true, "last_contact": stamp(last), "deduplicated": true})
			return
		}
		if now-last < 60 {
			w.Header().Set("Retry-After", "60")
			problem(w, 429, "report_rate_limited")
			return
		}
		_, e = tx.ExecContext(r.Context(), "UPDATE installs SET version=?,ha=?,last_contact=?,devices=? WHERE id=?", x.Version, x.HA, now, optional, x.ID)
	}
	if e != nil {
		problem(w, 503, "unavailable")
		return
	}
	if !enforceStorageCapacity(
		w, r, tx, "reports", maximumHistoricalReports,
	) {
		return
	}

	if _, e = tx.ExecContext(r.Context(), "INSERT INTO reports VALUES(?,?,?,?)", x.ID, now, x.Version, x.HA); e != nil {
		problem(w, 503, "unavailable")
		return
	}
	if tx.Commit() != nil {
		problem(w, 503, "unavailable")
		return
	}
	respond(w, 200, map[string]any{"accepted": true, "last_contact": stamp(now)})
}
func stamp(t int64) string { return time.Unix(t, 0).UTC().Format(time.RFC3339) }
func (a *app) remove(w http.ResponseWriter, r *http.Request) {
	key, ok := token(r)
	if !ok {
		problem(w, 401, "invalid_write_token")
		return
	}
	var x struct {
		ID string `json:"installation_id"`
	}
	if !readJSON(w, r, &x) {
		return
	}
	if !idRE.MatchString(x.ID) {
		problem(w, 400, "invalid_installation_id")
		return
	}
	result, e := a.db.ExecContext(r.Context(), "DELETE FROM installs WHERE id=? AND key_hash=?", x.ID, key[:])
	if e != nil {
		problem(w, 503, "unavailable")
		return
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		problem(w, 404, "installation_not_found")
		return
	}
	respond(w, 200, map[string]bool{"deleted": true})
}
func (a *app) getView(id string) (*view, error) {
	if !idRE.MatchString(id) {
		return nil, sql.ErrNoRows
	}
	v := &view{ID: id, History: []record{}}
	var optional string
	var p string
	if e := a.db.QueryRow("SELECT product,devices FROM installs WHERE id=?", id).Scan(&p, &optional); e != nil {
		return nil, e
	}
	rows, e := a.db.Query("SELECT contact,version,ha FROM reports WHERE id=? ORDER BY contact DESC", id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var t int64
		x := record{Product: p, ID: id}
		if e = rows.Scan(&t, &x.Version, &x.HA); e != nil {
			return nil, e
		}
		x.Contact = stamp(t)
		v.History = append(v.History, x)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if optional != "" {
		v.Devices = &devices{}
		if e = json.Unmarshal([]byte(optional), v.Devices); e != nil {
			return nil, e
		}
	}
	return v, nil
}
func (a *app) lookup(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	if r.ParseForm() != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	id := strings.TrimSpace(r.PostForm.Get("installation_id"))
	p := page{Title: "Installation records", Current: "home", ID: id}
	v, e := a.getView(id)
	if errors.Is(e, sql.ErrNoRows) {
		p.Error = "No retained records match that identifier. Check the identifier and try again."
	} else if e != nil {
		p.Error = "Records are temporarily unavailable."
	} else {
		p.View = v
		b, _ := json.MarshalIndent(v, "", "  ")
		p.JSON = string(b)
		if r.PostForm.Get("action") == "export" {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Disposition", "attachment; filename=installation-records.json")
			w.Write(b)
			return
		}
	}
	a.renderPublicHome(w, p)
}
func (a *app) allProducts() ([]product, error) { return a.catalogProducts(false) }
func (a *app) catalogProducts(public bool) ([]product, error) {
	q := "SELECT slug,name,prefix,ha,devices,enabled,listed,repository FROM products"
	if public {
		q += " WHERE listed=1"
	}
	rows, e := a.db.Query(q + " ORDER BY name")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var ps []product
	for rows.Next() {
		var p product
		if e = rows.Scan(&p.Slug, &p.Name, &p.Prefix, &p.HA, &p.Devices, &p.Enabled, &p.Listed, &p.Repository); e != nil {
			return nil, e
		}
		ps = append(ps, p)
	}
	return ps, rows.Err()
}
func (a *app) productsPage(w http.ResponseWriter, r *http.Request) {
	p, e := a.catalogProducts(true)
	if e != nil {
		http.Error(w, "unavailable", 503)
		return
	}
	a.render(w, "products", page{Title: "Participating software", Current: "products", Products: p})
}
func (a *app) statistics(p *page, public bool) error {
	now := time.Now().Unix()
	var e error
	where := ""
	if public {
		where = " WHERE product IN (SELECT slug FROM products WHERE listed=1)"
	}
	e = a.db.QueryRow("SELECT COUNT(*),COALESCE(SUM(last_contact>=?),0),COALESCE(SUM(last_contact>=?),0),COALESCE(SUM(last_contact>=?),0) FROM installs"+where, now-30*86400, now-7*86400, now-86400).Scan(&p.Total, &p.Active, &p.Week, &p.Today)
	if e != nil {
		return e
	}
	q := "SELECT product,version,COUNT(*) FROM installs WHERE last_contact>=?"
	if public {
		q += " AND product IN (SELECT slug FROM products WHERE listed=1)"
	}
	q += " GROUP BY product,version"
	if public {
		q += " HAVING COUNT(*)>=5"
	}
	q += " ORDER BY product,COUNT(*) DESC"
	rows, e := a.db.Query(q, now-30*86400)
	if e != nil {
		return e
	}
	for rows.Next() {
		var s stat
		if e = rows.Scan(&s.Product, &s.Version, &s.Count); e != nil {
			rows.Close()
			return e
		}
		p.Stats = append(p.Stats, s)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	if !public {
		rows, e = a.db.Query("SELECT product,devices FROM installs WHERE last_contact>=? AND devices<>''", now-30*86400)
		if e != nil {
			return e
		}
		totals := map[string]int{}
		for rows.Next() {
			var prod, raw string
			if e = rows.Scan(&prod, &raw); e != nil {
				rows.Close()
				return e
			}
			var d devices
			if json.Unmarshal([]byte(raw), &d) == nil {
				totals[prod+"\x00"+"All reported devices"] += d.Total
				for m, n := range d.Models {
					totals[prod+"\x00"+m] += n
				}
			}
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for k, n := range totals {
			parts := strings.Split(k, "\x00")
			p.Devices = append(p.Devices, stat{parts[0], parts[1], n})
		}
		sort.Slice(p.Devices, func(i, j int) bool {
			return p.Devices[i].Product+p.Devices[i].Version < p.Devices[j].Product+p.Devices[j].Version
		})
	}
	return nil
}
func (a *app) statsPage(w http.ResponseWriter, r *http.Request) {
	p := page{Title: "Installation statistics", Current: "statistics", Public: a.public}
	if a.public {
		if e := a.statistics(&p, true); e != nil {
			http.Error(w, "unavailable", 503)
			return
		}
		if p.Total < 5 {
			p.Public = false
		}
	}
	a.render(w, "statistics", p)
}
func (a *app) auth(w http.ResponseWriter, r *http.Request) bool {
	if _, ok := a.session(r); ok {
		return true
	}
	if r.Method == http.MethodGet {
		http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
	} else {
		http.Error(w, "Authentication required.", http.StatusUnauthorized)
	}
	return false
}
func (a *app) admin(w http.ResponseWriter, r *http.Request) {
	if !a.auth(w, r) {
		return
	}
	p := page{Title: "Administration", Current: "admin", CSRF: a.sessionCSRF(r)}
	var e error
	p.Products, e = a.allProducts()
	if e != nil || a.statistics(&p, false) != nil {
		http.Error(w, "unavailable", 503)
		return
	}
	name := "admin"
	switch r.URL.Path {
	case "/admin/products":
		name = "admin-products"
		p.Title = "Software registry"
		p.Current = "admin-products"
	case "/admin/products/register":
		name = "admin-register"
		p.Title = "Register software"
		p.Current = "admin-register"
	case "/admin/statistics":
		name = "admin-statistics"
		p.Title = "Installation statistics"
		p.Current = "admin-statistics"
	case "/admin/devices":
		name = "admin-devices"
		p.Title = "Device statistics"
		p.Current = "admin-devices"
	}
	a.render(w, name, p)
}
func (a *app) adminProduct(w http.ResponseWriter, r *http.Request) {
	if !a.auth(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if r.ParseForm() != nil || !a.validCSRF(r) {
		http.Error(w, "invalid form", 403)
		return
	}
	slug := r.PostForm.Get("slug")
	if !slugRE.MatchString(slug) {
		http.Error(w, "invalid product", 400)
		return
	}
	var e error
	var result sql.Result
	switch r.PostForm.Get("action") {
	case "enable", "disable":
		result, e = a.db.Exec("UPDATE products SET enabled=? WHERE slug=?", r.PostForm.Get("action") == "enable", slug)
	case "hide", "show":
		result, e = a.db.Exec("UPDATE products SET listed=? WHERE slug=?", r.PostForm.Get("action") == "show", slug)
	case "repository":
		repo, valid := normalizeRepository(r.PostForm.Get("repository"))
		if !valid {
			http.Error(w, "Use a Gigabyte Grove GitHub repository URL or owner/name.", 400)
			return
		}
		result, e = a.db.Exec("UPDATE products SET repository=? WHERE slug=?", repo, slug)
	case "register":
		name := strings.TrimSpace(r.PostForm.Get("name"))
		prefix := r.PostForm.Get("prefix")
		if len(name) < 2 || len(name) > 80 || !prefixRE.MatchString(prefix) {
			http.Error(w, "invalid product details", 400)
			return
		}
		repo, valid := normalizeRepository(r.PostForm.Get("repository"))
		if !valid {
			http.Error(w, "Invalid repository.", 400)
			return
		}
		result, e = a.db.Exec("INSERT INTO products(slug,name,prefix,ha,devices,enabled,listed,repository) VALUES(?,?,?,?,?,0,0,?)", slug, name, prefix, r.PostForm.Get("ha") == "on", false, repo)
	default:
		http.Error(w, "invalid action", 400)
		return
	}
	if e != nil {
		http.Error(w, "product update failed; check for duplicate slug or prefix", 409)
		return
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		http.Error(w, "Product not found.", 404)
		return
	}
	http.Redirect(w, r, "/admin/products", 303)
}
func (a *app) cleanup() error {
	cut := time.Now().Add(-time.Duration(a.retention) * day).Unix()
	tx, e := a.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("DELETE FROM installs WHERE last_contact<?", cut); e != nil {
		return e
	}
	if _, e = tx.Exec("DELETE FROM reports WHERE contact<?", cut); e != nil {
		return e
	}
	return tx.Commit()
}
func (a *app) render(w http.ResponseWriter, name string, p page) {
	p.Version = version
	p.Retention = a.retention
	var b bytes.Buffer
	if e := a.tmpl.ExecuteTemplate(&b, name, &p); e != nil {
		http.Error(w, "page unavailable", 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(b.Bytes())
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		client := http.Client{Timeout: 3 * time.Second}
		r, e := client.Get("http://127.0.0.1:8796/healthz")
		if e != nil {
			os.Exit(1)
		}
		defer r.Body.Close()
		if r.StatusCode != 200 {
			os.Exit(1)
		}
		return
	}
	data := env("TELEMETRY_DATA", "/data")
	if e := os.MkdirAll(data, 0700); e != nil {
		log.Fatal("cannot initialize data directory")
	}
	passwordFile := env("TELEMETRY_ADMIN_PASSWORD_FILE", filepath.Join(data, "admin-password"))
	if len(os.Args) == 2 && os.Args[1] == "reset-admin-password" {
		if e := resetAdminPassword(passwordFile); e != nil {
			log.Fatal("administrator password reset failed: ", e)
		}
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "backup" {
		// Back up the existing schema before any upgrade migration changes it.
		db, err := sql.Open("sqlite", filepath.Join(data, "telemetry.db"))
		if err != nil {
			log.Fatal("backup failed")
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		if _, err = db.Exec("PRAGMA busy_timeout=5000"); err != nil {
			log.Fatal("backup failed")
		}
		if _, err = db.Exec("VACUUM INTO ?", os.Args[2]); err != nil {
			log.Fatal("backup failed")
		}
		return
	}
	db, e := openDB(filepath.Join(data, "telemetry.db"))
	if e != nil {
		log.Fatal("database initialization failed")
	}
	defer db.Close()
	if len(os.Args) == 2 && os.Args[1] == "reset-admin-totp" {
		if e := resetTOTP(db); e != nil {
			log.Fatal("two-factor reset failed")
		}
		fmt.Println("Two-factor authentication reset. Restart the service before signing in.")
		return
	}
	pw, e := os.ReadFile(passwordFile)
	if e != nil {
		log.Fatal("administrator password file is required")
	}
	password := strings.TrimSpace(string(pw))

	retention, e := strconv.Atoi(env("TELEMETRY_RETENTION_DAYS", "365"))
	if e != nil || retention < 30 || retention > 365 {
		log.Fatal("retention must be 30–365 days")
	}
	a, e := newApp(db, password, retention, env("TELEMETRY_PUBLIC_STATS", "false") == "true")
	if e != nil {
		log.Fatal("template initialization failed")
	}
	a.passwordFile = passwordFile
	if a.cleanup() != nil {
		log.Fatal("retention cleanup failed")
	}
	go func() {
		for range time.NewTicker(time.Hour).C {
			if a.cleanup() != nil {
				log.Print("retention cleanup failed")
			}
		}
	}()
	s := &http.Server{Addr: env("TELEMETRY_LISTEN", ":8796"), Handler: a.routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 45 * time.Second, IdleTimeout: 45 * time.Second, MaxHeaderBytes: 8192, ErrorLog: log.New(io.Discard, "", 0)}
	fmt.Println("Gigabyte Grove Open Telemetry " + version + " listening")
	if e = s.ListenAndServe(); e != nil && !errors.Is(e, http.ErrServerClosed) {
		log.Fatal("listen failed")
	}
}
