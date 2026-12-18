package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// fakeProject is a pierd with one project, which can be renamed, moved and
// deleted. Asked for by an old name, it answers with the one it has now.
type fakeProject struct {
	name, address string
	old           map[string]bool
	got           []string // what was asked of it, beyond looking
}

func (f *fakeProject) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	answer := func(status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(v)
	}
	if r.URL.Path == "/api/session" {
		answer(200, map[string]any{"user": map[string]string{"role": "member"}})
		return
	}
	name, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/api/projects/"), "/")
	if f.name == "" || (name != f.name && !f.old[name]) {
		answer(404, map[string]string{"error": "there's no project called " + name})
		return
	}
	var body map[string]any
	json.NewDecoder(r.Body).Decode(&body)
	if r.Method != http.MethodGet {
		b, _ := json.Marshal(body)
		f.got = append(f.got, r.Method+" "+r.URL.Path+" "+string(b))
	}
	host := func() string { return f.address + ".example.com" }
	switch {
	case r.Method == http.MethodGet && rest == "":
		answer(200, map[string]any{"name": f.name, "address": host(), "url": "https://" + host()})
	case r.Method == http.MethodPut && rest == "name":
		was := host()
		f.old[f.name] = true
		if move, said := body["move_address"].(bool); move || (!said && f.address == f.name) {
			f.address = body["name"].(string)
		}
		f.name = body["name"].(string)
		answer(200, map[string]any{"name": f.name, "address": host(), "url": "https://" + host(), "old_address": was})
	case r.Method == http.MethodPut && rest == "address":
		if f.address = body["subdomain"].(string); f.address == "" {
			f.address = f.name
		}
		answer(200, map[string]any{"host": host(), "url": "https://" + host()})
	case r.Method == http.MethodDelete && rest == "" && name == f.name:
		f.name = ""
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodDelete && rest == "":
		answer(409, map[string]string{"error": name + " is called " + f.name + " now. Delete it by that name."})
	default:
		answer(404, map[string]string{"error": "not found"})
	}
}

// linkedFolder is a pierd with the project blog, and a folder linked to it
// to run commands in.
func linkedFolder(t *testing.T) *fakeProject {
	t.Helper()
	f := &fakeProject{name: "blog", address: "blog", old: map[string]bool{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	t.Setenv("PIER_SERVER", srv.URL)
	t.Setenv("PIER_TOKEN", "token")
	t.Chdir(t.TempDir())
	if err := writeLink(".", link{Project: "blog", Server: srv.URL}); err != nil {
		t.Fatal(err)
	}
	return f
}

func linkedTo(t *testing.T) string {
	t.Helper()
	l, err := readLink(".")
	if err != nil {
		return ""
	}
	return l.Project
}

func TestRenameFollowsTheLinkedFolder(t *testing.T) {
	f := linkedFolder(t)
	if err := renameCmd([]string{"journal"}); err != nil {
		t.Fatal(err)
	}
	if f.name != "journal" || f.address != "journal" || linkedTo(t) != "journal" {
		t.Fatalf("renamed to %q at %q, folder linked to %q", f.name, f.address, linkedTo(t))
	}
	if err := renameCmd([]string{"journal", "diary", "--keep-address"}); err != nil {
		t.Fatal(err)
	}
	if f.name != "diary" || f.address != "journal" || linkedTo(t) != "diary" {
		t.Fatalf("renamed to %q at %q, folder linked to %q", f.name, f.address, linkedTo(t))
	}
	// An address that isn't the name stays put, unless it's told to move.
	if err := renameCmd([]string{"notes", "--move-address"}); err != nil {
		t.Fatal(err)
	}
	if f.address != "notes" {
		t.Fatalf("production is at %q", f.address)
	}
	for _, args := range [][]string{{}, {"a", "b", "c"}, {"x", "--keep-address", "--move-address"}} {
		if err := renameCmd(args); err == nil {
			t.Errorf("pier rename %v was taken", args)
		}
	}
}

func TestAddressMovesAndGoesBack(t *testing.T) {
	f := linkedFolder(t)
	for _, c := range []struct {
		args []string
		want string
	}{{nil, "blog"}, {[]string{"journal"}, "journal"}, {nil, "journal"}, {[]string{"--reset"}, "blog"}} {
		if err := addressCmd(c.args); err != nil || f.address != c.want {
			t.Fatalf("pier address %v: at %q, %v", c.args, f.address, err)
		}
	}
	if err := addressCmd([]string{"a", "--reset"}); err == nil {
		t.Error("a name and --reset together were taken")
	}
}

// A script has to name the project and say --yes, and the name has to be the
// one the project has now.
func TestDeleteIsAskedForByName(t *testing.T) {
	f := linkedFolder(t)
	for _, args := range [][]string{{}, {"--yes"}, {"blog"}, {"blog", "shop", "--yes"}} {
		if err := deleteCmd(args); err == nil || f.name != "blog" {
			t.Fatalf("pier delete %v: %v", args, err)
		}
	}
	if len(f.got) != 0 {
		t.Fatalf("pierd was asked to %v", f.got)
	}
	if err := renameCmd([]string{"journal"}); err != nil {
		t.Fatal(err)
	}
	if err := deleteCmd([]string{"blog", "--yes"}); err == nil || f.name != "journal" {
		t.Fatalf("deleted by a name it no longer has: %v", err)
	}
	if err := deleteCmd([]string{"journal", "--yes"}); err != nil || f.name != "" {
		t.Fatalf("pier delete journal --yes: %v", err)
	}
	if _, err := os.Stat(".pier"); err == nil {
		t.Error("the folder is still linked to the deleted project")
	}
}

// Deleting one project leaves a folder linked to another alone.
func TestDeleteLeavesOtherLinks(t *testing.T) {
	f := linkedFolder(t)
	c := loadConfig()
	if err := writeLink(".", link{Project: "shop", Server: c.Server}); err != nil {
		t.Fatal(err)
	}
	if err := deleteCmd([]string{"blog", "--yes"}); err != nil || f.name != "" {
		t.Fatal(err)
	}
	if linkedTo(t) != "shop" {
		t.Fatalf("the folder is linked to %q", linkedTo(t))
	}
}
