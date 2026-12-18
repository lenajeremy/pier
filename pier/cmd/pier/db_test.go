package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
)

// dbServer is a pierd with the project blog. engine is what a create makes
// whatever was asked for, as an old pierd does; empty is what was asked.
func dbServer(t *testing.T, engine string) *[]string {
	t.Helper()
	var got []string
	var made string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer := func(status int, v any) {
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(v)
		}
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodGet {
			got = append(got, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+string(body)))
		}
		switch strings.TrimPrefix(r.URL.Path, "/api/projects/blog") {
		case "":
			answer(200, map[string]string{"name": "blog"})
		case "/database":
			if r.Method == http.MethodPost {
				var req struct{ Engine string }
				json.Unmarshal(body, &req)
				if made = engine; made == "" {
					made = req.Engine
				}
			}
			answer(200, map[string]any{"enabled": true, "database": map[string]any{
				"engine": made, "data_bytes": 8192,
				"databases": []any{map[string]any{"name": "production", "environments": []string{"production"}, "variable": "DATABASE_URL", "bytes": 8192}},
			}})
		case "/database/copy":
			if r.URL.Query().Get("db") == "nope" {
				answer(404, map[string]string{"error": "There's no database by that name."})
				return
			}
			io.WriteString(w, "SQLite format 3")
		case "/database/query":
			s := func(v string) *string { return &v }
			answer(200, map[string]any{
				"results": []any{
					map[string]any{"columns": []any{}, "rows": []any{}, "tag": "UPDATE 2"},
					map[string]any{"columns": []any{map[string]string{"name": "id"}, map[string]string{"name": "note"}}, "rows": [][]*string{{s("1"), s("a\tb\nc\x1b[31m")}, {s("2"), nil}}, "tag": "SELECT 2"},
				},
				"error": map[string]string{"message": "no such table: x"},
			})
		default:
			answer(404, map[string]string{"error": "not found"})
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("PIER_SERVER", srv.URL)
	t.Setenv("PIER_TOKEN", "token")
	t.Chdir(t.TempDir())
	if err := writeLink(".", link{Project: "blog", Server: srv.URL}); err != nil {
		t.Fatal(err)
	}
	return &got
}

// printed is what a command writes to its output.
func printed(t *testing.T, run func() error) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	was := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = was }()
	rerr := run()
	w.Close()
	out, _ := io.ReadAll(r)
	return string(out), rerr
}

func TestDBCreatePicksAnEngine(t *testing.T) {
	got := dbServer(t, "")
	out, err := printed(t, func() error { return dbCmd([]string{"create", "--sqlite"}) })
	if err != nil || !strings.Contains(out, "blog has SQLite") {
		t.Errorf("%q, %v", out, err)
	}
	if want := []string{`POST /api/projects/blog/database {"engine":"sqlite"}`}; !slices.Equal(*got, want) {
		t.Errorf("asked %q", *got)
	}
	for _, args := range [][]string{{"create", "--sqlite", "--postgres"}, {"create", "--sqlite", "--memory", "512"}} {
		if err := dbCmd(args); err == nil {
			t.Errorf("%q was taken", args)
		}
	}
	if len(*got) != 1 {
		t.Errorf("asked %q", *got)
	}
	out, err = printed(t, func() error { return dbCmd(nil) })
	if err != nil || !strings.Contains(out, "SQLite") || !strings.Contains(out, "pier db pull blog") || strings.Contains(out, "Connections") {
		t.Errorf("%q, %v", out, err)
	}
}

func TestAnOldServerMakesPostgres(t *testing.T) {
	dbServer(t, "postgres")
	if err := dbCmd([]string{"create", "--sqlite"}); err == nil || !strings.Contains(err.Error(), "too old") {
		t.Errorf("%v", err)
	}
}

func TestDBPull(t *testing.T) {
	dbServer(t, "sqlite")
	if _, err := printed(t, func() error { return dbCmd([]string{"pull"}) }); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile("blog.db"); string(b) != "SQLite format 3" {
		t.Errorf("saved %q", b)
	}
	// The file may be what someone works with, so it isn't written over.
	os.WriteFile("blog.db", []byte("mine"), 0o600)
	if err := dbCmd([]string{"pull"}); err == nil {
		t.Error("a file was written over")
	}
	if b, _ := os.ReadFile("blog.db"); string(b) != "mine" {
		t.Errorf("now %q", b)
	}
	if err := dbCmd([]string{"pull", "--db", "nope", "--output", "x.db"}); err == nil || !strings.Contains(err.Error(), "no database by that name") {
		t.Errorf("%v", err)
	}
	if _, err := os.Stat("x.db"); err == nil {
		t.Error("a failed copy left a file")
	}
}

func TestDBQuery(t *testing.T) {
	got := dbServer(t, "sqlite")
	out, err := printed(t, func() error { return dbCmd([]string{"query", "SELECT 1", "--db", "production"}) })
	if err == nil || err.Error() != "no such table: x" {
		t.Errorf("%v", err)
	}
	if want := "id\tnote\n1\ta\\tb\\nc[31m\n2\t\n"; out != want {
		t.Errorf("printed %q", out)
	}
	if want := []string{`POST /api/projects/blog/database/query {"db":"production","sql":"SELECT 1"}`}; !slices.Equal(*got, want) {
		t.Errorf("asked %q", *got)
	}
	if err := dbCmd([]string{"query"}); err == nil {
		t.Error("nothing to run was taken")
	}
}
