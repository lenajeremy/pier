package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"pier/internal/names"
)

func renameStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "pier.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func hosts(t *testing.T, st *Store) []string {
	t.Helper()
	all, err := st.Aliases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, a := range all {
		out = append(out, a.Host)
	}
	slices.Sort(out)
	return out
}

// A rename changes what a project is called and where it's reached. What it
// owns stays filed where it was, and links to its deployments keep working.
func TestRenameProject(t *testing.T) {
	ctx := context.Background()
	st := renameStore(t)
	const base = "example.com"
	if err := st.CreateProject(ctx, Project{Name: "blog"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetVariable(ctx, Variable{Project: "blog", Scope: TargetProduction, Name: "API_KEY", Value: "sealed"}); err != nil {
		t.Fatal(err)
	}
	point := func(id, kind, branch string) string {
		t.Helper()
		target := TargetProduction
		if kind == KindBranch {
			target = TargetPreview
		}
		if err := st.CreateDeployment(ctx, Deployment{ID: id, Project: "blog", Branch: branch, Status: Ready, Target: target}); err != nil {
			t.Fatal(err)
		}
		host, err := st.PointAddress(ctx, Alias{Project: "blog", Kind: kind, Branch: branch, DeploymentID: id}, base)
		if err != nil {
			t.Fatal(err)
		}
		return host
	}
	point("aaaaaa", KindProduction, "main")
	point("bbbbbb", KindBranch, "feat/search")

	p, err := st.RenameProject(ctx, "blog", "journal", true, base)
	if err != nil || p.Key != "blog" || p.Name != "journal" || p.Label() != "journal" {
		t.Fatalf("renamed to %+v, %v", p, err)
	}
	if got := hosts(t, st); !slices.Equal(got, []string{"feat-search--journal.example.com", "journal.example.com"}) {
		t.Fatalf("addresses after the rename: %v", got)
	}
	if vars, err := st.Variables(ctx, "blog"); err != nil || len(vars) != 1 {
		t.Fatalf("variables after the rename: %v, %v", vars, err)
	}
	for _, name := range []string{"journal", "blog"} {
		if p, err := st.FindProject(ctx, name); err != nil || p.Key != "blog" || p.Name != "journal" {
			t.Fatalf("%s found %+v, %v", name, p, err)
		}
	}
	// What was built before keeps the address it had; what's built now gets
	// one of the new name's.
	if d, _ := st.Deployment(ctx, "aaaaaa"); d.Host(base) != "blog-aaaaaa.example.com" {
		t.Fatalf("an old deployment moved to %s", d.Host(base))
	}
	if host := point("cccccc", KindProduction, "main"); host != "journal.example.com" {
		t.Fatalf("the next build went to %s", host)
	}
	if d, _ := st.Deployment(ctx, "cccccc"); d.Host(base) != "journal-cccccc.example.com" {
		t.Fatalf("a new deployment is at %s", d.Host(base))
	}
	// Nothing about a restart undoes it.
	if err := st.AlignAliases(ctx, base); err != nil {
		t.Fatal(err)
	}
	if got := hosts(t, st); !slices.Equal(got, []string{"feat-search--journal.example.com", "journal.example.com"}) {
		t.Fatalf("addresses after a restart: %v", got)
	}

	// The name it gave up is free, and then it's the new project's alone.
	if err := st.CreateProject(ctx, Project{Name: "blog"}); err != nil {
		t.Fatal(err)
	}
	second, err := st.FindProject(ctx, "blog")
	if err != nil || second.Key == "blog" || second.Name != "blog" || !names.ValidProject(second.Key) {
		t.Fatalf("a second blog is %+v, %v", second, err)
	}
	if vars, err := st.Variables(ctx, second.Key); err != nil || len(vars) != 0 {
		t.Fatalf("the second blog has the first one's variables: %v, %v", vars, err)
	}
	if err := st.DeleteProject(ctx, second.Key); err != nil {
		t.Fatal(err)
	}
	if _, err := st.FindProject(ctx, "blog"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("blog still finds something once its project is deleted: %v", err)
	}
	// And back again.
	if p, err := st.RenameProject(ctx, "blog", "blog", true, base); err != nil || p.Name != "blog" {
		t.Fatalf("renaming back: %+v, %v", p, err)
	}
	if p, err := st.FindProject(ctx, "journal"); err != nil || p.Key != "blog" {
		t.Fatalf("journal found %+v, %v", p, err)
	}
}

// Production can stay where it is, and then nobody else can take its address.
func TestRenameProjectKeepsItsAddress(t *testing.T) {
	ctx := context.Background()
	st := renameStore(t)
	const base = "example.com"
	for _, name := range []string{"blog", "docs"} {
		if err := st.CreateProject(ctx, Project{Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.CreateDeployment(ctx, Deployment{ID: "aaaaaa", Project: "blog", Branch: "main", Status: Ready, Target: TargetProduction}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.PointAddress(ctx, Alias{Project: "blog", Kind: KindProduction, Branch: "main", DeploymentID: "aaaaaa"}, base); err != nil {
		t.Fatal(err)
	}
	p, err := st.RenameProject(ctx, "blog", "journal", false, base)
	if err != nil || p.Name != "journal" || p.Label() != "blog" {
		t.Fatalf("renamed to %+v, %v", p, err)
	}
	if got := hosts(t, st); !slices.Equal(got, []string{"blog.example.com"}) {
		t.Fatalf("addresses: %v", got)
	}
	if err := st.CreateProject(ctx, Project{Name: "blog"}); !errors.Is(err, ErrTaken) {
		t.Fatalf("a new project took an address in use: %v", err)
	}
	for _, taken := range []string{"journal", "blog"} {
		if _, err := st.RenameProject(ctx, "docs", taken, true, base); !errors.Is(err, ErrTaken) {
			t.Fatalf("docs could be renamed %s: %v", taken, err)
		}
	}
	if p, err := st.FindProject(ctx, "docs"); err != nil || p.Name != "docs" {
		t.Fatalf("a refused rename changed %+v, %v", p, err)
	}
	if _, err := st.RenameProject(ctx, "nope", "x", true, base); !errors.Is(err, ErrNotFound) {
		t.Fatalf("renaming nothing: %v", err)
	}
	// Renaming it to the address it kept needs nothing to move.
	if p, err := st.RenameProject(ctx, "blog", "blog", false, base); err != nil || p.Subdomain != "" || p.Label() != "blog" {
		t.Fatalf("renamed back to %+v, %v", p, err)
	}
}

// Two long branches can come to share an address under a longer name. The
// one that moved last keeps it.
func TestRenameProjectWithBranchesThatCollide(t *testing.T) {
	ctx := context.Background()
	st := renameStore(t)
	const base = "example.com"
	if err := st.CreateProject(ctx, Project{Name: "app"}); err != nil {
		t.Fatal(err)
	}
	const long = "a-project-with-quite-a-long-name-now"
	stem := "feature-that-takes-a-long-time-to-describe-in-words"
	for i, branch := range []string{stem + "-1", stem + "-2"} {
		id := []string{"aaaaaa", "bbbbbb"}[i]
		if err := st.CreateDeployment(ctx, Deployment{ID: id, Project: "app", Branch: branch, Status: Ready, Target: TargetPreview}); err != nil {
			t.Fatal(err)
		}
		if _, err := st.PointAddress(ctx, Alias{Project: "app", Kind: KindBranch, Branch: branch, DeploymentID: id}, base); err != nil {
			t.Fatal(err)
		}
	}
	before := len(hosts(t, st))
	if _, err := st.RenameProject(ctx, "app", long, true, base); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{names.Branch(long, stem+"-1", base): true, names.Branch(long, stem+"-2", base): true}
	if got := hosts(t, st); len(got) != len(want) || !want[got[0]] {
		t.Fatalf("%d addresses became %v, want %v", before, got, want)
	}
}

// Activity is filed by key while a project lives, and by the name people
// knew once it's gone, without joining another project's.
func TestActivityAfterADelete(t *testing.T) {
	ctx := context.Background()
	st := renameStore(t)
	if err := st.CreateProject(ctx, Project{Name: "blog"}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordEvent(ctx, "blog", "Deployed", "", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.RenameProject(ctx, "blog", "journal", true, "example.com"); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateProject(ctx, Project{Name: "blog"}); err != nil { // a second blog, under another key
		t.Fatal(err)
	}
	second, err := st.FindProject(ctx, "blog")
	if err != nil {
		t.Fatal(err)
	}
	key := second.Key
	if err := st.RecordEvent(ctx, key, "Deployed the second", "", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteProject(ctx, key); err != nil {
		t.Fatal(err)
	}
	if es, err := st.Events(ctx, "blog", 0); err != nil || len(es) != 2 || es[0].Title != "Deployed" {
		t.Fatalf("the first project's activity is %+v, %v", es, err)
	}
	if err := st.DeleteProject(ctx, "blog"); err != nil {
		t.Fatal(err)
	}
	if es, err := st.Events(ctx, "journal", 0); err != nil || len(es) != 2 || es[0].Title != "Deployed" {
		t.Fatalf("after deleting journal its activity is %+v, %v", es, err)
	}
}

// A git push finds a renamed project by its old name, and a name whose key
// is in use gets a project of its own.
func TestPushProject(t *testing.T) {
	ctx := context.Background()
	st := renameStore(t)
	if key, err := st.PushProject(ctx, "blog"); err != nil || key != "blog" {
		t.Fatalf("a first push is filed under %q, %v", key, err)
	}
	if _, err := st.FindProject(ctx, "blog"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a connection alone made a project: %v", err)
	}
	if _, err := st.EnsureProject(ctx, "blog"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.RenameProject(ctx, "blog", "journal", true, "example.com"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"blog", "journal"} {
		if key, err := st.PushProject(ctx, name); err != nil || key != "blog" {
			t.Fatalf("pushing to %s is filed under %q, %v", name, key, err)
		}
	}
	// Another project takes the name, then goes. Its name must not lead a
	// push into the renamed project, whose key it is.
	second, err := st.EnsureProject(ctx, "x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.RenameProject(ctx, second, "blog", true, "example.com"); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteProject(ctx, second); err != nil {
		t.Fatal(err)
	}
	key, err := st.PushProject(ctx, "blog")
	if err != nil || key == "blog" {
		t.Fatalf("a push to a deleted project's name is filed under %q, %v", key, err)
	}
	if p, err := st.FindProject(ctx, "blog"); err != nil || p.Key != key {
		t.Fatalf("blog is %+v, %v", p, err)
	}
}

// A server that's updated keeps every name and every deployment's address.
func TestMigrateToRenames(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "pier.db")
	old, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	old.SetMaxOpenConns(1)
	for _, m := range append([]string{schema}, migrations[:26]...) {
		if _, err := old.ExecContext(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{
		"PRAGMA user_version = 26",
		"INSERT INTO projects(name,created_at,subdomain) VALUES('google-prep-os',1,'prep')",
		"INSERT INTO deployments(id,project,branch,commit_sha,message,status,created_at) VALUES('aaaaaa','google-prep-os','main','1','m','ready',1)",
	} {
		if _, err := old.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p, err := st.FindProject(ctx, "google-prep-os")
	if err != nil || p.Key != "google-prep-os" || p.Name != "google-prep-os" || p.Label() != "prep" {
		t.Fatalf("after the update the project is %+v, %v", p, err)
	}
	if d, err := st.Deployment(ctx, "aaaaaa"); err != nil || d.Host("example.com") != "google-prep-os-aaaaaa.example.com" {
		t.Fatalf("after the update the deployment is at %s, %v", d.Host("example.com"), err)
	}
	// An update that's undone leaves the old release on this database. The
	// projects it makes have a name too.
	if _, err := st.db.ExecContext(ctx, "INSERT INTO projects(name,created_at) VALUES('made-by-the-old-one',2)"); err != nil {
		t.Fatal(err)
	}
	if p, err := st.FindProject(ctx, "made-by-the-old-one"); err != nil || p.Name != p.Key {
		t.Fatalf("a project the old release made is %+v, %v", p, err)
	}
}
