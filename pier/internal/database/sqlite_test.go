package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"pier/internal/apphost"
	"pier/internal/store"
)

// The tests' own binary is the worker, as pierd is in life.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == WorkerCommand {
		if err := Worker(os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// withSQLite is a manager and the project shop, which has SQLite.
func withSQLite(t *testing.T) (*Manager, *store.Store) {
	t.Helper()
	m, st, _ := newManager(t, nil)
	m.Files = filepath.Join(t.TempDir(), "sqlite")
	ctx := context.Background()
	if err := st.CreateProject(ctx, store.Project{Name: "shop"}); err != nil {
		t.Fatal(err)
	}
	if err := m.CreateSQLite(ctx, "shop", "Ada"); err != nil {
		t.Fatal(err)
	}
	return m, st
}

// app opens a database's file as its app would.
func app(t *testing.T, m *Manager, name string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", m.file("shop", name)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func exec1(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func count(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAnyUsersAppCanWriteItsFile(t *testing.T) {
	m, _ := withSQLite(t)
	perm := func(path string) fs.FileMode {
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return fi.Mode().Perm()
	}
	if p := perm(m.folder("shop", "production")); p != 0o777 {
		t.Errorf("the folder is %o", p)
	}
	if p := perm(m.file("shop", "production")); p != 0o666 {
		t.Errorf("the file is %o", p)
	}
	if p := perm(m.Files); p&0o077 != 0 {
		t.Errorf("other users on the server can get to the folders: %o", p)
	}
	// What SQLite keeps beside it is open to the app's user as well, even
	// when Pier made it.
	db := app(t, m, "production")
	exec1(t, db, `PRAGMA journal_mode=WAL`)
	exec1(t, db, `CREATE TABLE t(a)`)
	for _, beside := range []string{"-wal", "-shm"} {
		if p := perm(m.file("shop", "production") + beside); p != 0o666 {
			t.Errorf("%s is %o", beside, p)
		}
	}
}

func TestWhatAnAppGets(t *testing.T) {
	m, _ := withSQLite(t)
	ctx := context.Background()
	if err := m.AddDatabase(ctx, "shop", Spec{Name: "events", Environments: []string{"production"}, Variable: "EVENTS"}, "Ada"); err != nil {
		t.Fatal(err)
	}
	env, access, err := m.For(ctx, "shop", store.TargetProduction)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"DATABASE_URL=file:/data/production/data.db", "DATABASE_PATH=/data/production/data.db", "EVENTS=file:/data/events/data.db", "EVENTS_PATH=/data/events/data.db"}
	if !slices.Equal(env, want) {
		t.Errorf("env %q", env)
	}
	mounts := []apphost.Mount{{Source: m.folder("shop", "production"), Target: "/data/production"}, {Source: m.folder("shop", "events"), Target: "/data/events"}}
	if !slices.Equal(access.Mounts, mounts) || len(access.Networks) != 0 {
		t.Errorf("access %+v", access)
	}
	// A preview gets its own, and can't see production's.
	env, access, err = m.For(ctx, "shop", store.TargetPreview)
	if err != nil || len(access.Mounts) != 1 || access.Mounts[0].Target != "/data/preview" || env[0] != "DATABASE_URL=file:/data/preview/data.db" {
		t.Errorf("a preview gets %q, %+v, %v", env, access, err)
	}
	// One database's path and another's variable can't be the same.
	if err := m.AddDatabase(ctx, "shop", Spec{Name: "other", Environments: []string{"production"}, Variable: "DATABASE_PATH"}, "Ada"); err == nil {
		t.Error("two databases give production DATABASE_PATH")
	}
	if u, err := m.LocalURL(ctx, "shop", "", "ignored"); err != nil || u != "file:/data/production/data.db" {
		t.Errorf("url %q, %v", u, err)
	}
	if s, err := m.Secrets(ctx, "shop"); err != nil || len(s) != 0 {
		t.Errorf("secrets %q, %v", s, err)
	}
}

func cells(rows [][]*string) string {
	var out []string
	for _, r := range rows {
		var line []string
		for _, v := range r {
			if v == nil {
				line = append(line, "NULL")
			} else {
				line = append(line, *v)
			}
		}
		out = append(out, strings.Join(line, "|"))
	}
	return strings.Join(out, "\n")
}

func TestBrowsingAFile(t *testing.T) {
	m, _ := withSQLite(t)
	ctx := context.Background()
	db := app(t, m, "production")
	exec1(t, db, `CREATE TABLE users(id INTEGER PRIMARY KEY, "full name" VARCHAR(80), joined DATETIME, photo BLOB, score REAL)`)
	exec1(t, db, `CREATE TABLE orders(user_id INTEGER REFERENCES users, n INTEGER, PRIMARY KEY (user_id, n)) WITHOUT ROWID`)
	exec1(t, db, `CREATE VIEW names AS SELECT "full name" FROM users`)
	exec1(t, db, `INSERT INTO users VALUES (1,'Ada','2026-12-18T10:00:00Z',zeroblob(100),1.5),(2,'Bo',NULL,x'0102',NULL),(3,'Cy','2026-12-18 11:00:00',NULL,3)`)
	exec1(t, db, `INSERT INTO orders VALUES (1,1),(1,2)`)

	tables, err := m.Tables(ctx, "shop", "")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range tables {
		got = append(got, fmt.Sprintf("%s.%s %s %d %v", x.Schema, x.Name, x.Kind, x.Rows, x.Bytes > 0))
	}
	if want := []string{"main.names view 0 false", "main.orders table 2 true", "main.users table 3 true"}; !slices.Equal(got, want) {
		t.Errorf("tables %q", got)
	}

	page, err := m.Rows(ctx, "shop", "production", "main", "users", "id", true, "score IS NOT NULL -- scored", 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	// Dates come as the app wrote them.
	if want := "3|Cy|2026-12-18 11:00:00|NULL|3\n1|Ada|2026-12-18T10:00:00Z|\\x" + strings.Repeat("00", 64) + "…(100 bytes)|1.5"; cells(page.Rows) != want {
		t.Errorf("rows:\n%s", cells(page.Rows))
	}
	if page.Count != 2 || page.More || !slices.Equal(page.Key, []string{"id"}) || page.Columns[1] != (Column{"full name", "varchar(80)"}) {
		t.Errorf("page %+v", page)
	}
	page, err = m.Rows(ctx, "shop", "production", "main", "orders", "", false, "", 1, 1)
	if err != nil || cells(page.Rows) != "1|2" || page.Refs["user_id"] != (Ref{"main", "users", "id"}) || !slices.Equal(page.Key, []string{"user_id", "n"}) {
		t.Errorf("orders %+v, %v", page, err)
	}

	for _, where := range []string{`1); DELETE FROM users; --`, `1); DELETE FROM users WHERE (1`, `nope = 1`, `(`} {
		var qe *QueryError
		if _, err := m.Rows(ctx, "shop", "production", "main", "users", "", false, where, 0, 50); !errors.As(err, &qe) {
			t.Errorf("the filter %q: %v", where, err)
		}
	}
	if n := count(t, db, "users"); n != 3 {
		t.Fatalf("a filter changed the table: %d rows", n)
	}
	if _, err := m.Rows(ctx, "shop", "production", "main", "nope", "", false, "", 0, 50); err == nil {
		t.Error("read a table that isn't there")
	}
}

func TestQueriesOnAFile(t *testing.T) {
	m, st := withSQLite(t)
	ctx := context.Background()
	run := func(q string) QueryOutcome {
		t.Helper()
		out, err := m.Query(ctx, "shop", "", q, "Ada")
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return out
	}
	tags := func(o QueryOutcome) string {
		var out []string
		for _, r := range o.Results {
			out = append(out, r.Tag)
		}
		if o.Error != nil {
			out = append(out, "error: "+o.Error.Message)
		}
		return strings.Join(out, ", ")
	}
	for _, c := range []struct{ sql, want string }{
		{`CREATE TABLE t(a INTEGER PRIMARY KEY, b TEXT UNIQUE); INSERT INTO t(b) VALUES ('x;y'),('z'); SELECT * FROM t`, "CREATE TABLE, INSERT 2, SELECT 2"},
		{`UPDATE t SET b = b || '!'`, "UPDATE 2"},
		{`INSERT INTO t(b) VALUES ('r') RETURNING a`, "INSERT 1"},
		{`WITH x AS (SELECT 1) DELETE FROM t WHERE b = 'r'`, "DELETE 1"},
		{`CREATE TRIGGER tr AFTER INSERT ON t BEGIN UPDATE t SET b = lower(b); SELECT 1; END; SELECT 1;`, "CREATE TRIGGER, SELECT 1"},
		{`PRAGMA user_version = 4; PRAGMA user_version`, "PRAGMA, SELECT 1"},
		{`VACUUM`, "VACUUM"},
		{`-- nothing`, ""},
		// An error undoes what ran before it.
		{`DELETE FROM t; INSERT INTO t VALUES (1,'a'),(1,'b')`, "DELETE 2, error: UNIQUE constraint failed: t.a"},
		{`SELECT count(*) FROM t WHERE b IN ('x;y!','z!')`, "SELECT 1"},
		{`BEGIN; DELETE FROM t`, "BEGIN, DELETE 2"},
	} {
		if got := tags(run(c.sql)); got != c.want {
			t.Errorf("%s: %s, want %s", c.sql, got, c.want)
		}
	}
	if got := cells(run(`SELECT count(*) FROM t`).Results[0].Rows); got != "2" {
		t.Errorf("%s rows left; an error or an open transaction was kept", got)
	}
	out := run("SELECT 1;\nSELECT *\nFORM t")
	if out.Error == nil || out.Error.Position != len("SELECT 1;\nSELECT *\nF") {
		t.Errorf("error %+v", out.Error)
	}
	if out := run(`PRAGMA user_version=5; nonsense`); out.Error == nil || !out.Error.Partial {
		t.Errorf("error %+v", out.Error)
	}
	out = run(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n) SELECT i FROM n`)
	if len(out.Results) != 1 || len(out.Results[0].Rows) != MaxRows || !out.Results[0].Truncated {
		t.Errorf("a query with no end: %+v", out.Error)
	}
	events, err := st.Events(ctx, "shop", 0)
	if err != nil || len(events) == 0 {
		t.Fatalf("events %v, %v", events, err)
	}
	for _, e := range events {
		if strings.Contains(e.Detail, "x;y") {
			t.Errorf("the activity shows a query's values: %s", e.Detail)
		}
	}
}

// A query must reach its own database and nothing else: pierd's has every
// project's secrets in it.
func TestAQueryCantReachOtherFiles(t *testing.T) {
	m, _ := withSQLite(t)
	ctx := context.Background()
	secret := filepath.Join(t.TempDir(), "pier.db")
	db, err := sql.Open("sqlite", secret)
	if err != nil {
		t.Fatal(err)
	}
	exec1(t, db, `CREATE TABLE users(password)`)
	exec1(t, db, `INSERT INTO users VALUES ('hunter2')`)
	db.Close()
	taken := filepath.Join(t.TempDir(), "taken.db")
	for _, q := range []string{
		`ATTACH '` + secret + `' AS p; SELECT * FROM p.users`,
		`ATTACH '` + secret + `' AS p`,
		`VACUUM INTO '` + taken + `'`,
		`VACUUM main INTO '` + taken + `'`,
		`SELECT load_extension('` + secret + `')`,
		`PRAGMA writable_schema=ON; UPDATE sqlite_schema SET sql = 'x'`,
	} {
		if out, err := m.Query(ctx, "shop", "", q, "Ada"); err != nil || out.Error == nil {
			t.Errorf("%s: %+v, %v", q, out, err)
		}
	}
	if exists(taken) {
		t.Error("a query wrote another file")
	}
	// Nor through a link the app put where its database was.
	file := m.file("shop", "production")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, file); err != nil {
		t.Fatal(err)
	}
	if out, err := m.Query(ctx, "shop", "", `SELECT * FROM users`, "Ada"); err == nil {
		t.Errorf("a link was followed: %+v", out)
	}
	if _, err := m.Backup(ctx, "shop", "production", store.BackupManual, "Ada"); err == nil {
		t.Error("a link was backed up")
	}
	if _, err := m.Backup(ctx, "shop", "production", store.BackupBeforeDelete, "Ada"); err == nil {
		t.Error("a link was backed up before deleting")
	}
	if _, err := compress(file, filepath.Join(t.TempDir(), "x")); err == nil {
		t.Error("a link was copied as it is")
	}
}

func TestBackupsOfAFile(t *testing.T) {
	m, st := withSQLite(t)
	ctx := context.Background()
	db := app(t, m, "production")
	exec1(t, db, `CREATE TABLE t(a)`)
	exec1(t, db, `INSERT INTO t VALUES (1),(2)`)
	// Part of a change the app hasn't finished stays out of it.
	if b, err := m.Backup(ctx, "shop", "production", store.BackupManual, "Ada"); err != nil || b.Bytes == 0 || b.Engine != store.SQLite {
		t.Fatalf("backup %+v, %v", b, err)
	}
	exec1(t, db, `DELETE FROM t`)
	exec1(t, db, `CREATE TABLE later(a)`)
	all, _ := st.Backups(ctx, "shop")
	if all[0].Engine != store.SQLite || !strings.HasSuffix(all[0].File, ".db.gz") {
		t.Errorf("recorded as %+v", all[0])
	}
	if err := m.Restore(ctx, "shop", all[0].ID, "Ada"); err != nil {
		t.Fatal(err)
	}
	// The app's open connection sees the restored data.
	if n := count(t, db, "t"); n != 2 {
		t.Errorf("%d rows after the restore", n)
	}
	if err := db.QueryRow(`SELECT * FROM later`).Scan(new(int)); err == nil || errors.Is(err, sql.ErrNoRows) {
		t.Error("a table made after the backup is still there")
	}
	if b, err := st.LastBackup(ctx, "shop", "production", store.BackupBeforeRestore); err != nil || b.Bytes == 0 {
		t.Errorf("no backup before the restore: %v", err)
	}
	left, _ := filepath.Glob(filepath.Join(m.projectDir("shop"), ".*"))
	if len(left) > 0 {
		t.Errorf("left behind: %q", left)
	}

	path, err := m.Copy(ctx, "shop", "production")
	if err != nil {
		t.Fatal(err)
	}
	copied, _ := sql.Open("sqlite", path)
	if n := count(t, copied, "t"); n != 2 {
		t.Errorf("the copy has %d rows", n)
	}
	copied.Close()
	os.Remove(path)
}

func TestADamagedFileCanBeRestored(t *testing.T) {
	m, st := withSQLite(t)
	ctx := context.Background()
	db := app(t, m, "production")
	exec1(t, db, `CREATE TABLE t(a)`)
	exec1(t, db, `INSERT INTO t VALUES (1)`)
	good, err := m.Backup(ctx, "shop", "production", store.BackupManual, "Ada")
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	file := m.file("shop", "production")
	if err := os.WriteFile(file, []byte(strings.Repeat("not a database ", 1000)), 0o666); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Tables(ctx, "shop", ""); !errors.Is(err, errDamaged) {
		t.Errorf("tables: %v", err)
	}
	if _, err := m.Backup(ctx, "shop", "production", store.BackupNightly, ""); err == nil {
		t.Error("a nightly backup of a damaged file counted as done")
	}
	if err := m.Restore(ctx, "shop", good.ID, "Ada"); err != nil {
		t.Fatal(err)
	}
	if n := count(t, app(t, m, "production"), "t"); n != 1 {
		t.Errorf("%d rows", n)
	}
	if fi, _ := os.Stat(file); fi.Mode().Perm() != 0o666 {
		t.Errorf("the restored file is %o", fi.Mode().Perm())
	}
	// And the damaged one was kept.
	if b, err := st.LastBackup(ctx, "shop", "production", store.BackupBeforeRestore); err != nil || b.Bytes == 0 {
		t.Errorf("the damaged file wasn't kept: %v", err)
	}
}

func TestDeletingSQLite(t *testing.T) {
	m, st := withSQLite(t)
	ctx := context.Background()
	if err := m.DropDatabase(ctx, "shop", "preview", "Ada"); err != nil {
		t.Fatal(err)
	}
	if exists(m.folder("shop", "preview")) || !exists(m.file("shop", "production")) {
		t.Error("the wrong files went")
	}
	if err := m.Delete(ctx, "shop", "Ada"); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(m.Files, "shop")) {
		t.Error("the files are still there")
	}
	if _, err := m.Status(ctx, "shop"); !errors.Is(err, ErrNone) {
		t.Errorf("status: %v", err)
	}
	b, err := st.LastBackup(ctx, "shop", "production", store.BackupBeforeDelete)
	if err != nil {
		t.Fatal(err)
	}
	// With a new database it can go back, by the same name.
	if err := m.CreateSQLite(ctx, "shop", "Ada"); err != nil {
		t.Fatal(err)
	}
	if err := m.Restore(ctx, "shop", b.ID, "Ada"); err != nil {
		t.Error(err)
	}
	// Deleting the project keeps its backups and a last one for a while.
	if err := st.DeleteProject(ctx, "shop"); err != nil {
		t.Fatal(err)
	}
	if err := m.Purge(ctx, "shop", "store"); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(m.Files, "shop")) {
		t.Error("a deleted project's files are still there")
	}
	for _, name := range []string{"production", "preview"} {
		if kept, _ := filepath.Glob(filepath.Join(m.Backups, "deleted", "store-*", "last-"+name+".db.gz")); len(kept) != 1 {
			t.Errorf("%s's last backup: %q", name, kept)
		}
	}
	if temp, _ := filepath.Glob(filepath.Join(m.Backups, "deleted", "store-*", "last-*.db")); len(temp) > 0 {
		t.Errorf("left behind: %q", temp)
	}
}

// What an app keeps in a folder of its own can't always be deleted by Pier.
func TestFilesAnAppLeftAreMovedAside(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can delete anything")
	}
	m, _ := withSQLite(t)
	locked := filepath.Join(m.folder("shop", "production"), "uploads")
	if err := os.MkdirAll(filepath.Join(locked, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.Chmod(locked, 0o555)
	if err := m.DropDatabase(context.Background(), "shop", "production", "Ada"); err != nil {
		t.Fatal(err)
	}
	if exists(m.folder("shop", "production")) {
		t.Error("the folder is still in the way")
	}
	left, _ := filepath.Glob(filepath.Join(m.Files, leftFolder, "shop-production-*"))
	if len(left) != 1 {
		t.Fatalf("moved to %q", left)
	}
	t.Cleanup(func() { os.Chmod(filepath.Join(left[0], "uploads"), 0o755) })
}

func TestWhatOnlyAServerHas(t *testing.T) {
	m, _ := withSQLite(t)
	m.External = "db.example.com:5432"
	ctx := context.Background()
	if err := m.SetMemory(ctx, "shop", 512, "Ada"); !errors.Is(err, ErrNoServer) {
		t.Errorf("memory: %v", err)
	}
	if err := m.Restart(ctx, "shop", "Ada"); !errors.Is(err, ErrNoServer) {
		t.Errorf("restart: %v", err)
	}
	if _, _, err := m.CreateExternal(ctx, "shop", "production", "Ada"); !errors.Is(err, ErrNoServer) {
		t.Errorf("external: %v", err)
	}
	if err := m.CreateSQLite(ctx, "shop", "Ada"); !errors.Is(err, store.ErrExists) {
		t.Errorf("a second one: %v", err)
	}
	if !exists(m.file("shop", "production")) {
		t.Error("asking for a second one deleted the first")
	}
	st, err := m.Status(ctx, "shop")
	if err != nil || st.Engine != store.SQLite || st.Problem != "" || st.DataBytes == 0 {
		t.Errorf("status %+v, %v", st, err)
	}
	// The loop backs it up nightly and asks Docker nothing.
	later := time.Now().AddDate(0, 0, 2)
	m.Now = func() time.Time { return later }
	m.check(ctx)
	if _, err := m.Store.LastBackup(ctx, "shop", "production", store.BackupNightly); err != nil {
		t.Errorf("no nightly backup: %v", err)
	}
}

// A file that brings the worker down mustn't take pierd with it.
func TestAWorkerThatDies(t *testing.T) {
	m, _ := withSQLite(t)
	m.Worker = []string{"/bin/sh", "-c", "kill -BUS $$"}
	if _, err := m.Tables(context.Background(), "shop", ""); err == nil || !strings.Contains(err.Error(), "stopped part way") {
		t.Errorf("tables: %v", err)
	}
}

func TestStatements(t *testing.T) {
	for _, c := range []struct {
		sql  string
		want []string
	}{
		{"", nil},
		{" ; ;; -- x;\n/* ; */", nil},
		{"select 1", []string{"select 1"}},
		{"select ';' ; select \";\" ; select [;], `;`;", []string{"select ';'", `select ";"`, "select [;], `;`"}},
		{"select 'it''s; fine'; select 2", []string{"select 'it''s; fine'", "select 2"}},
		{"select 1 -- a;b\n, 2; select 3", []string{"select 1 -- a;b\n, 2", "select 3"}},
		{"create temp trigger a after insert on t begin select case when 1 then 2 end; delete from t; end; select 1",
			[]string{"create temp trigger a after insert on t begin select case when 1 then 2 end; delete from t; end", "select 1"}},
		{"create table trigger_log(a); select 1", []string{"create table trigger_log(a)", "select 1"}},
		{"select 'open", []string{"select 'open"}},
		{"héllo; (select 1)", []string{"héllo", "(select 1)"}},
	} {
		var got []string
		for _, s := range statements(c.sql) {
			got = append(got, s.text)
			if !strings.HasPrefix(c.sql[s.at:], s.text) {
				t.Errorf("%q: %q isn't at %d", c.sql, s.text, s.at)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q split into %q", c.sql, got)
		}
	}
}
