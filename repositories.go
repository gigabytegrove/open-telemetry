package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type githubRepository struct {
	Name       string `json:"name"`
	FullName   string `json:"full_name"`
	Private    bool   `json:"private"`
	Archived   bool   `json:"archived"`
	Visibility string `json:"visibility"`
}
type repoChoice struct {
	FullName, Name, Slug, Prefix, Linked, Visibility string
	Private, Archived                                bool
}
type importSnapshot struct {
	SessionHash [32]byte
	ID          string
	Expires     time.Time
	Choices     map[string]repoChoice
}

// Only one outbound repository discovery may run at a time.
var repositoryDiscoverySlot = make(chan struct{}, 1)

func repositorySessionHash(r *http.Request) ([32]byte, bool) {
	cookie, err := r.Cookie(adminCookie)
	if err != nil || len(cookie.Value) != 43 {
		return [32]byte{}, false
	}
	return sha256.Sum256([]byte(cookie.Value)), true
}

func snapshotOwnedBy(snapshot importSnapshot, r *http.Request) bool {
	key, ok := repositorySessionHash(r)
	return ok && subtle.ConstantTimeCompare(
		key[:], snapshot.SessionHash[:],
	) == 1
}

func (a *app) revokeRepositoryImport() {
	a.repoMu.Lock()
	a.repoImport = importSnapshot{}
	a.repoMu.Unlock()
}

var nonSlug = regexp.MustCompile("[^a-z0-9-]+")
var nonPrefix = regexp.MustCompile("[^A-Z0-9]+")

func suggestSlug(name string) string {
	s := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		s = "gg-" + s
	}
	if len(s) < 2 {
		s = "gg-" + s
	}
	if len(s) > 40 {
		s = strings.TrimRight(s[:40], "-")
	}
	return s
}
func suggestPrefix(name string) string {
	s := nonPrefix.ReplaceAllString(strings.ToUpper(name), "")
	if s == "" || s[0] < 'A' || s[0] > 'Z' {
		s = "GG" + s
	}
	if len(s) > 5 {
		s = s[:5]
	}
	h := sha256.Sum256([]byte(strings.ToLower(name)))
	return fmt.Sprintf("%s%X", s, h[:3])
}
func (a *app) repositoryPage(w http.ResponseWriter, r *http.Request) {
	if !a.auth(w, r) {
		return
	}
	a.render(w, "repositories", page{Title: "GitHub repository discovery", Current: "admin-repositories", CSRF: a.sessionCSRF(r)})
}
func (a *app) repositoryForm(w http.ResponseWriter, r *http.Request, limit int64) bool {
	if !a.auth(w, r) {
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if r.ParseForm() != nil || !a.validCSRF(r) {
		http.Error(w, "Invalid form.", 403)
		return false
	}
	return true
}
func validGitHubAPIDestination(u *url.URL) bool {
	return u != nil &&
		u.Scheme == "https" &&
		u.Host == "api.github.com" &&
		u.User == nil &&
		u.Fragment == "" &&
		u.Path == "/orgs/gigabytegrove/repos"
}

func (a *app) fetchRepositories(ctx context.Context, pat string) ([]githubRepository, error) {
	client := a.githubClient
	if client == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.Proxy = nil
		transport.MaxIdleConns = 2
		transport.MaxIdleConnsPerHost = 2
		transport.MaxConnsPerHost = 2
		transport.ResponseHeaderTimeout = 8 * time.Second
		transport.TLSHandshakeTimeout = 5 * time.Second
		transport.MaxResponseHeaderBytes = 65536
		defer transport.CloseIdleConnections()

		client = &http.Client{
			Transport: transport,
			Timeout:   12 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	// Never follow redirects, including when a custom client is used.
	isolated := *client
	isolated.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	isolated.Jar = nil
	client = &isolated

	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	var all []githubRepository
	seen := map[string]bool{}
	for n := 1; n <= 10; n++ {
		url := fmt.Sprintf("https://api.github.com/orgs/gigabytegrove/repos?type=all&sort=full_name&direction=asc&per_page=100&page=%d", n)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, errors.New("GitHub request could not be created.")
		}
		if !validGitHubAPIDestination(req.URL) {
			return nil, errors.New("Invalid GitHub API destination.")
		}
		req.Header.Set("Authorization", "Bearer "+pat)
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		req.Header.Set("User-Agent", "GigabyteGrove-Open-Telemetry")
		res, err := client.Do(req)
		if err != nil {
			return nil, errors.New("Could not contact GitHub. Check outbound HTTPS and retry.")
		}
		if res.StatusCode != 200 {
			res.Body.Close()
			return nil, fmt.Errorf("GitHub returned HTTP %d. Verify the token, repository access and organization approval.", res.StatusCode)
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, 8*1024*1024+1))
		res.Body.Close()
		if err != nil || len(raw) > 8*1024*1024 {
			return nil, errors.New("GitHub response exceeded the supported size or could not be read.")
		}
		var repos []githubRepository
		if json.Unmarshal(raw, &repos) != nil {
			return nil, errors.New("GitHub returned an invalid repository list.")
		}
		for _, repo := range repos {
			canonical, valid := normalizeRepository(repo.FullName)
			if !valid || canonical == "" || !strings.EqualFold(canonical, "gigabytegrove/"+repo.Name) {
				continue
			}
			k := strings.ToLower(canonical)
			if !seen[k] {
				seen[k] = true
				all = append(all, repo)
			}
		}
		if len(repos) < 100 || !strings.Contains(res.Header.Get("Link"), `rel="next"`) {
			return all, nil
		}
	}
	return nil, errors.New("Repository inventory exceeds 1,000 results. Restrict the token to the intended repositories.")
}
func (a *app) discoverRepositories(w http.ResponseWriter, r *http.Request) {
	if !a.repositoryForm(w, r, 8192) {
		return
	}
	p := page{Title: "GitHub repository discovery", Current: "admin-repositories", CSRF: a.sessionCSRF(r)}
	pat := strings.TrimSpace(r.PostForm.Get("pat"))
	r.PostForm.Del("pat")
	r.Form.Del("pat")
	if len(pat) < 10 || len(pat) > 1024 || strings.ContainsAny(pat, " \t\r\n") {
		p.Error = "Enter a valid GitHub personal access token."
		a.render(w, "repositories", p)
		return
	}
	owner, ok := repositorySessionHash(r)
	if !ok {
		http.Error(w, "Authentication required.", 401)
		return
	}

	select {
	case repositoryDiscoverySlot <- struct{}{}:
		defer func() { <-repositoryDiscoverySlot }()
	default:
		w.Header().Set("Retry-After", "5")
		http.Error(w, "Repository discovery already running.", 503)
		return
	}

	repos, err := a.fetchRepositories(r.Context(), pat)
	pat = ""
	if err != nil {
		p.Error = err.Error()
		a.render(w, "repositories", p)
		return
	}
	existing, err := a.allProducts()
	if err != nil {
		http.Error(w, "unavailable", 503)
		return
	}
	bySlug := map[string]product{}
	byRepo := map[string]product{}
	for _, prod := range existing {
		bySlug[prod.Slug] = prod
		if prod.Repository != "" {
			byRepo[strings.ToLower(prod.Repository)] = prod
		}
	}
	snapshot := importSnapshot{SessionHash: owner, ID: secret(), Expires: time.Now().Add(15 * time.Minute), Choices: map[string]repoChoice{}}
	for _, repo := range repos {
		c := repoChoice{FullName: repo.FullName, Name: repo.Name, Slug: suggestSlug(repo.Name), Prefix: suggestPrefix(repo.Name), Private: repo.Private, Archived: repo.Archived}
		if prod, ok := byRepo[strings.ToLower(repo.FullName)]; ok {
			c.Linked = prod.Name
			c.Slug = prod.Slug
			c.Prefix = prod.Prefix
		} else if prod, ok := bySlug[c.Slug]; ok && prod.Repository == "" {
			c.Prefix = prod.Prefix
			c.Name = prod.Name
		}
		switch repo.Visibility {
		case "public", "private", "internal":
			c.Visibility = repo.Visibility
		default:
			if repo.Private {
				c.Visibility = "private"
			} else {
				c.Visibility = "public"
			}
		}
		snapshot.Choices[c.FullName] = c
		p.Repositories = append(p.Repositories, c)
	}
	a.repoMu.Lock()
	// Revalidate authorization after the outbound network request.
	if _, valid := a.session(r); !valid {
		a.repoMu.Unlock()
		http.Error(w, "Authentication required.", 401)
		return
	}
	a.repoImport = snapshot
	a.repoMu.Unlock()
	time.AfterFunc(time.Until(snapshot.Expires), func() {
		a.repoMu.Lock()
		defer a.repoMu.Unlock()
		if a.repoImport.ID == snapshot.ID {
			a.repoImport = importSnapshot{}
		}
	})
	p.ImportID = snapshot.ID
	a.render(w, "repositories", p)
}
func (a *app) importRepositories(w http.ResponseWriter, r *http.Request) {
	if !a.repositoryForm(w, r, 512*1024) {
		return
	}
	a.repoMu.Lock()
	defer a.repoMu.Unlock()
	snapshot := a.repoImport
	if snapshot.ID == "" ||
		!snapshotOwnedBy(snapshot, r) ||
		!time.Now().Before(snapshot.Expires) || subtle.ConstantTimeCompare([]byte(snapshot.ID), []byte(r.PostForm.Get("import_id"))) != 1 {
		http.Error(w, "Repository list expired. Discover repositories again.", 409)
		return
	}
	selected := r.PostForm["selected"]
	if len(selected) == 0 || len(selected) > len(snapshot.Choices) {
		http.Error(w, "Select at least one repository.", 400)
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "unavailable", 503)
		return
	}
	defer tx.Rollback()
	seen := map[string]bool{}
	for _, full := range selected {
		c, ok := snapshot.Choices[full]
		if !ok || c.Linked != "" || seen[full] {
			http.Error(w, "Invalid or already-linked repository selection.", 400)
			return
		}
		seen[full] = true
		slug := strings.TrimSpace(r.PostForm.Get("slug." + full))
		prefix := strings.TrimSpace(r.PostForm.Get("prefix." + full))
		name := strings.TrimSpace(r.PostForm.Get("name." + full))
		if !slugRE.MatchString(slug) || !prefixRE.MatchString(prefix) || len(name) < 2 || len(name) > 80 {
			http.Error(w, "Check the selected display names, slugs and prefixes.", 400)
			return
		}
		var oldRepo, oldPrefix string
		err = tx.QueryRowContext(r.Context(), "SELECT repository,prefix FROM products WHERE slug=?", slug).Scan(&oldRepo, &oldPrefix)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			_, err = tx.ExecContext(r.Context(), "INSERT INTO products(slug,name,prefix,ha,devices,enabled,listed,repository) VALUES(?,?,?,?,0,0,0,?)", slug, name, prefix, r.PostForm.Get("ha."+full) == "on", full)
		case err == nil:
			if oldRepo != "" && !strings.EqualFold(oldRepo, full) || oldPrefix != prefix {
				http.Error(w, "Existing product link or prefix conflicts with selection. No changes saved.", 409)
				return
			}
			_, err = tx.ExecContext(r.Context(), "UPDATE products SET repository=? WHERE slug=?", full, slug)
		}
		if err != nil {
			http.Error(w, "Import conflict or database error. No changes saved.", 409)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		http.Error(w, "Import could not be saved.", 503)
		return
	}
	a.repoImport = importSnapshot{}
	http.Redirect(w, r, "/admin/products", 303)
}
