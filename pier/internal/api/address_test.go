package api

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pier/internal/deploy"
	"pier/internal/router"
	"pier/internal/store"
)

// sites is a pierd with a router in front of it, so a test can ask for an
// address the way a browser does.
type sites struct {
	st    *store.Store
	dep   *deploy.Deployer
	call  func(method, path, body string, want int) string
	visit func(host string) string
	built func(project, target, branch, id string)
}

func newSites(t *testing.T, projects ...string) sites {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	st, err := store.Open(filepath.Join(root, "pier.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	for _, p := range projects {
		if _, err := st.EnsureProject(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listen := ln.Addr().String()
	ln.Close()
	dep := &deploy.Deployer{Store: st, Domain: "pier.localhost", PierHost: "pier.localhost", Deployments: root, ProductionBranch: "main",
		URL: func(host string) string { return "http://" + host }, Router: router.Caddy{Listen: []string{listen}, Storage: filepath.Join(root, "caddy")},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	t.Cleanup(func() { dep.Router.Stop() })
	a := &API{Store: st, Token: "fixture", Deployer: dep, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	api := httptest.NewServer(a.Public())
	t.Cleanup(api.Close)
	call := func(method, path, body string, want int) string {
		t.Helper()
		req, _ := http.NewRequest(method, api.URL+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer fixture")
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != want {
			t.Fatalf("%s %s %s: %d %s", method, path, body, resp.StatusCode, b)
		}
		return string(b)
	}
	visit := func(host string) string {
		t.Helper()
		req, _ := http.NewRequest("GET", "http://"+listen+"/", nil)
		req.Host = host
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}
	built := func(project, target, branch, id string) {
		t.Helper()
		if err := st.CreateDeployment(ctx, store.Deployment{ID: id, Project: project, Target: target, Branch: branch, Status: store.Ready}); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(root, id), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, id, "index.html"), []byte(id), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return sites{st, dep, call, visit, built}
}

// google-prep-os.example.com can become prep.example.com: production moves
// to the new name at once, the old one stops serving, and previews and each
// deployment's own address keep the project's name.
func TestRenamingProductionsAddress(t *testing.T) {
	ctx := context.Background()
	s := newSites(t, "blog", "docs")
	st, dep, call, visit := s.st, s.dep, s.call, s.visit
	built := func(id string) { s.built("blog", store.TargetProduction, "main", id) }
	built("a00001")
	if err := dep.SetProduction(ctx, "blog", "a00001"); err != nil {
		t.Fatal(err)
	}
	if got := visit("blog.pier.localhost"); got != "a00001" {
		t.Fatalf("production before the rename served %q", got)
	}

	if got := call("PUT", "/api/projects/blog/address", `{"subdomain":"journal"}`, 200); !strings.Contains(got, `"host":"journal.pier.localhost"`) {
		t.Fatalf("rename answered %s", got)
	}
	if got := visit("journal.pier.localhost"); got != "a00001" {
		t.Fatalf("the new address served %q", got)
	}
	if got := visit("blog.pier.localhost"); !strings.Contains(got, "Nothing is deployed") {
		t.Fatalf("the old address still served %q", got)
	}
	if got := visit("blog-a00001.pier.localhost"); got != "a00001" {
		t.Fatalf("the deployment's own address served %q", got)
	}
	for _, path := range []string{"/api/projects/blog/domains", "/api/projects/blog", "/api/projects"} {
		if got := call("GET", path, "", 200); !strings.Contains(got, "journal.pier.localhost") || strings.Contains(got, `"blog.pier.localhost"`) {
			t.Fatalf("%s still names the old address: %s", path, got)
		}
	}

	// The next production deployment goes to the new address too.
	built("a00002")
	if err := dep.SetProduction(ctx, "blog", "a00002"); err != nil {
		t.Fatal(err)
	}
	if got := visit("journal.pier.localhost"); got != "a00002" {
		t.Fatalf("a promote went elsewhere: the new address served %q", got)
	}

	// Names another project goes by, the dashboard's, and malformed ones.
	call("PUT", "/api/projects/docs/address", `{"subdomain":"journal"}`, 409)
	call("PUT", "/api/projects/docs/address", `{"subdomain":"blog"}`, 409)
	call("PUT", "/api/projects/blog/address", `{"subdomain":"docs"}`, 409)
	call("PUT", "/api/projects/blog/address", `{"subdomain":"pier"}`, 400)
	call("PUT", "/api/projects/blog/address", `{"subdomain":"two--dashes"}`, 400)
	call("PUT", "/api/projects/blog/address", `{"subdomain":"docs-c19e77"}`, 400)
	call("PUT", "/api/projects/nope/address", `{"subdomain":"x"}`, 404)
	// A new project can't take a renamed address either.
	call("POST", "/api/projects", `{"name":"journal"}`, 409)

	// A new base domain keeps the name the owner chose.
	if err := st.AlignAliases(ctx, "example.org"); err != nil {
		t.Fatal(err)
	}
	aliases, err := st.Aliases(ctx)
	if err != nil || len(aliases) != 1 || aliases[0].Host != "journal.example.org" {
		t.Fatalf("aliases after a new base domain: %+v, %v", aliases, err)
	}
	if err := st.AlignAliases(ctx, "pier.localhost"); err != nil {
		t.Fatal(err)
	}

	// Empty goes back to the project's name, and frees the old one.
	call("PUT", "/api/projects/blog/address", `{"subdomain":""}`, 200)
	if got := visit("blog.pier.localhost"); got != "a00002" {
		t.Fatalf("going back to the project's name served %q", got)
	}
	call("PUT", "/api/projects/docs/address", `{"subdomain":"journal"}`, 200)
}

// A renamed project goes by its new name everywhere, and takes its
// addresses along. Its old name still finds it, and what was built before
// stays at the address it had.
func TestRenamingAProject(t *testing.T) {
	ctx := context.Background()
	s := newSites(t, "blog", "docs")
	s.built("blog", store.TargetProduction, "main", "a00001")
	if err := s.dep.SetProduction(ctx, "blog", "a00001"); err != nil {
		t.Fatal(err)
	}
	s.built("blog", store.TargetPreview, "fix-rss", "b00001")
	if _, err := s.st.PointAddress(ctx, store.Alias{Project: "blog", Kind: store.KindBranch, Branch: "fix-rss", DeploymentID: "b00001"}, "pier.localhost"); err != nil {
		t.Fatal(err)
	}
	if err := s.dep.Sync(ctx); err != nil {
		t.Fatal(err)
	}

	got := s.call("PUT", "/api/projects/blog/name", `{"name":"journal"}`, 200)
	if !strings.Contains(got, `"name":"journal"`) || !strings.Contains(got, `"address":"journal.pier.localhost"`) || !strings.Contains(got, `"old_address":"blog.pier.localhost"`) {
		t.Fatalf("the rename answered %s", got)
	}
	for host, want := range map[string]string{
		"journal.pier.localhost":          "a00001",
		"fix-rss--journal.pier.localhost": "b00001",
		"blog-a00001.pier.localhost":      "a00001",
	} {
		if got := s.visit(host); got != want {
			t.Fatalf("%s served %q, want %s", host, got, want)
		}
	}
	if got := s.visit("blog.pier.localhost"); !strings.Contains(got, "Nothing is deployed") {
		t.Fatalf("the old address still served %q", got)
	}

	// Every page that names the project uses the new name, under both.
	for _, path := range []string{
		"/api/projects/journal", "/api/projects/blog", "/api/projects", "/api/board", "/api/projects/journal/deployments",
		"/api/projects/journal/deployments/a00001", "/api/projects/journal/settings", "/api/activity", "/api/activity?project=journal", "/api/activity?project=blog",
	} {
		got := s.call("GET", path, "", 200)
		if !strings.Contains(got, `"journal"`) || strings.Contains(got, `"blog"`) {
			t.Fatalf("%s doesn't go by the new name alone: %s", path, got)
		}
	}
	if got := s.call("GET", "/api/projects/blog/deployments/nope", "", 404); !strings.Contains(got, "journal has no deployment nope") {
		t.Fatalf("an error names the project as %s", got)
	}

	// Names that can't be taken.
	s.call("PUT", "/api/projects/journal/name", `{"name":"docs"}`, 409)
	s.call("PUT", "/api/projects/journal/name", `{"name":"pier"}`, 400)
	s.call("PUT", "/api/projects/journal/name", `{"name":"two--dashes"}`, 400)
	s.call("PUT", "/api/projects/journal/name", `{"name":"docs-c19e77"}`, 400)
	s.call("PUT", "/api/projects/journal/name", `{"name":""}`, 400)
	s.call("PUT", "/api/projects/docs/name", `{"name":"blog-c19e77"}`, 400) // an old deployment's shape
	s.call("PUT", "/api/projects/nope/name", `{"name":"x"}`, 404)

	// Production can stay where people know it.
	if got := s.call("PUT", "/api/projects/journal/name", `{"name":"diary","move_address":false}`, 200); !strings.Contains(got, `"address":"journal.pier.localhost"`) {
		t.Fatalf("keeping the address answered %s", got)
	}
	if got := s.visit("journal.pier.localhost"); got != "a00001" {
		t.Fatalf("the kept address served %q", got)
	}
	if got := s.visit("fix-rss--diary.pier.localhost"); got != "b00001" {
		t.Fatalf("the preview served %q", got)
	}
	// And an address the owner chose stays chosen unless they say.
	if got := s.call("PUT", "/api/projects/diary/name", `{"name":"notes"}`, 200); !strings.Contains(got, `"address":"journal.pier.localhost"`) {
		t.Fatalf("a chosen address moved: %s", got)
	}

	// Deleting takes today's name.
	if got := s.call("DELETE", "/api/projects/blog", "", 409); !strings.Contains(got, "blog is called notes now") {
		t.Fatalf("deleting by an old name answered %s", got)
	}
	s.call("DELETE", "/api/projects/notes", "", 204)
	s.call("GET", "/api/projects/notes", "", 404)
	s.call("GET", "/api/projects/blog", "", 404)
	if got := s.call("GET", "/api/activity?project=notes", "", 200); !strings.Contains(got, "Deleted project") || !strings.Contains(got, "Renamed the project") {
		t.Fatalf("a deleted project's activity is %s", got)
	}
}

// Shared variables are set and shown by the names projects have.
func TestSharedVariablesOfARenamedProject(t *testing.T) {
	tm := newTeam(t, false)
	ctx := context.Background()
	if err := tm.st.CreateProject(ctx, store.Project{Name: "blog"}); err != nil {
		t.Fatal(err)
	}
	if _, err := tm.st.RenameProject(ctx, "blog", "journal", true, "pier.localhost"); err != nil {
		t.Fatal(err)
	}
	if resp, body := tm.send(t, tm.owner, "POST", "/api/shared-variables", `{"name":"API_KEY","value":"x1","scopes":["production"],"projects":["journal"]}`); resp.StatusCode != 200 {
		t.Fatalf("sharing got %d %v", resp.StatusCode, body)
	}
	if _, body := tm.send(t, tm.owner, "GET", "/api/shared-variables", ""); !strings.Contains(fmt.Sprint(body), "projects:[journal]") {
		t.Fatalf("shared variables are %v", body)
	}
	if vars, err := tm.st.BuildVariables(ctx, "blog", store.TargetProduction); err != nil || len(vars) != 1 {
		t.Fatalf("the project builds with %v, %v", vars, err)
	}
}
