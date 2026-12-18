package database

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// A project's SQLite file belongs to its app, which can write anything to it
// and can cut it short while Pier reads it. So pierd never opens one itself:
// each operation runs in a process of its own, pierd sqlite-worker, which
// takes one request as JSON and answers with one. If the file brings that
// process down, pierd and every other project carry on.

// WorkerCommand is the argument that makes pierd a worker.
const WorkerCommand = "sqlite-worker"

// What a worker can be asked to do.
const (
	opCreate  = "create"  // make File, empty
	opCopy    = "copy"    // write a copy of File, as it is at one moment, to Copy
	opRestore = "restore" // replace what's in File with Copy
	opTables  = "tables"
	opRows    = "rows"
	opQuery   = "query"
)

type workerRequest struct {
	Op   string `json:"op"`
	File string `json:"file"`           // the app's database
	Copy string `json:"copy,omitempty"` // a file of Pier's own

	Table  string `json:"table,omitempty"`
	Sort   string `json:"sort,omitempty"`
	Desc   bool   `json:"desc,omitempty"`
	Where  string `json:"where,omitempty"`
	Offset int    `json:"offset,omitempty"`
	Limit  int    `json:"limit,omitempty"`

	SQL string `json:"sql,omitempty"`
}

type workerAnswer struct {
	Tables  []Table       `json:"tables,omitempty"`
	Page    *Page         `json:"page,omitempty"`
	Outcome *QueryOutcome `json:"outcome,omitempty"`

	Error   string      `json:"error,omitempty"`
	Query   *QueryError `json:"query,omitempty"`   // the error, when it's the SQL's
	Damaged bool        `json:"damaged,omitempty"` // the file isn't a database any more
}

// Worker does the one thing in asks of it, and writes the answer to out.
func Worker(in io.Reader, out io.Writer) error {
	// If the server runs out of memory, this goes before pierd does.
	if runtime.GOOS == "linux" {
		os.WriteFile("/proc/self/oom_score_adj", []byte("1000"), 0)
	}
	var req workerRequest
	var ans workerAnswer
	err := json.NewDecoder(in).Decode(&req)
	if err == nil {
		err = work(context.Background(), req, &ans)
	}
	if err != nil {
		var qe *QueryError
		if errors.As(err, &qe) {
			ans.Query = qe
		}
		ans.Error, ans.Damaged = err.Error(), damaged(err)
	}
	return json.NewEncoder(out).Encode(ans)
}

func work(ctx context.Context, req workerRequest, ans *workerAnswer) (err error) {
	switch req.Op {
	case opCreate:
		return createFile(ctx, req.File)
	case opCopy:
		return copyFile(ctx, req.File, req.Copy)
	case opRestore:
		return restoreFile(ctx, req.File, req.Copy)
	case opTables:
		ans.Tables, err = fileTables(ctx, req.File)
	case opRows:
		ans.Page, err = fileRows(ctx, req)
	case opQuery:
		ans.Outcome, err = fileQuery(ctx, req.File, req.SQL)
	default:
		err = fmt.Errorf("a worker can't %q", req.Op)
	}
	return err
}

// maxLength is the longest value SQLite may make or read here, so a query
// can't use up the server's memory.
const maxLength = 64 << 20

// open opens an app's database, to read it or to change it too. What it runs
// can't reach another file: ATTACH, and VACUUM INTO, which attaches, are off.
func open(ctx context.Context, file string, write bool) (*sql.Conn, func(), error) {
	// The app can put a link in its folder, to a file of Pier's. SQLite
	// follows a link in the name it's given, so the name is checked first,
	// and what it opened is checked after.
	fi, err := os.Lstat(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, errors.New("the database's file is gone; the app may have deleted it")
	}
	if err != nil {
		return nil, nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, nil, errors.New("the database's file was replaced by something that isn't a file")
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(file))
	if err != nil {
		return nil, nil, err
	}
	file = filepath.Join(dir, filepath.Base(file))
	q := url.Values{"mode": {"ro"}, "_defensive": {"1"}, "_pragma": {"busy_timeout(5000)", "trusted_schema(0)", "foreign_keys(1)"}}
	if write {
		q.Set("mode", "rw")
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: file, RawQuery: q.Encode()}).String())
	if err != nil {
		return nil, nil, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		db.Close()
		return nil, nil, err
	}
	done := func() { conn.Close(); db.Close() }
	var seq int
	var name, opened string
	err = conn.QueryRowContext(ctx, `PRAGMA database_list`).Scan(&seq, &name, &opened)
	if err == nil && opened != file {
		err = errors.New("the database's file was replaced while it was being opened")
	}
	if err == nil {
		_, err = sqlite.Limit(conn, sqlite3.SQLITE_LIMIT_ATTACHED, 0)
	}
	if err == nil {
		_, err = sqlite.Limit(conn, sqlite3.SQLITE_LIMIT_LENGTH, maxLength)
	}
	if err != nil {
		done()
		return nil, nil, err
	}
	return conn, done, nil
}

// damaged reports whether err says the file isn't a working database.
func damaged(err error) bool {
	var se *sqlite.Error
	if !errors.As(err, &se) {
		return false
	}
	code := se.Code() & 0xff
	return code == sqlite3.SQLITE_CORRUPT || code == sqlite3.SQLITE_NOTADB
}

// createFile makes an empty database any user can write to, since an app
// runs as whichever user its image says. SQLite gives the files it keeps
// beside it the same permissions. The folder above is Pier's alone.
func createFile(ctx context.Context, file string) error {
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	err = f.Chmod(0o666)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return setJournal(ctx, file)
}

// setJournal has reads and writes not wait for each other, which the file
// remembers. That needs memory shared between the app and pierd, which
// Docker on a Mac can't give them.
func setJournal(ctx context.Context, file string) error {
	mode := "WAL"
	if runtime.GOOS != "linux" {
		mode = "DELETE"
	}
	conn, done, err := open(ctx, file, true)
	if err != nil {
		return err
	}
	defer done()
	// The version is written so that the file has its first page, and opens
	// read-only before the app has used it.
	_, err = conn.ExecContext(ctx, `PRAGMA journal_mode=`+mode+`; PRAGMA user_version=0`)
	return err
}

// copyFile writes a compact copy of the database as it is at one moment.
// The app can go on writing meanwhile.
func copyFile(ctx context.Context, file, to string) error {
	conn, done, err := open(ctx, file, true)
	if err != nil {
		return err
	}
	defer done()
	// The copy is the only other file it ever opens, and its name is Pier's.
	if _, err := sqlite.Limit(conn, sqlite3.SQLITE_LIMIT_ATTACHED, 10); err != nil {
		return err
	}
	if _, err := sqlite.Limit(conn, sqlite3.SQLITE_LIMIT_LENGTH, 1<<30); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, `VACUUM INTO ?`, to)
	return err
}

// restoreFile replaces everything in the database with a copy's, in one
// transaction: if it fails nothing changes, and apps that have the file open
// see the restored data from their next read. A file too damaged to open as
// a database is emptied first.
func restoreFile(ctx context.Context, file, from string) error {
	err := restoreInto(ctx, file, from)
	if !damaged(err) {
		return err
	}
	f, err := os.OpenFile(file, os.O_RDWR|os.O_TRUNC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	for _, beside := range []string{"-wal", "-shm", "-journal"} {
		if err := os.Remove(file + beside); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := setJournal(ctx, file); err != nil {
		return err
	}
	return restoreInto(ctx, file, from)
}

func restoreInto(ctx context.Context, file, from string) error {
	conn, done, err := open(ctx, file, true)
	if err != nil {
		return err
	}
	defer done()
	src := (&url.URL{Scheme: "file", Path: from, RawQuery: "mode=ro"}).String()
	if err := conn.Raw(func(c any) error {
		b, err := c.(interface {
			NewRestore(string) (*sqlite.Backup, error)
		}).NewRestore(src)
		if err != nil {
			return err
		}
		// The app may be writing; it's waited for, up to half a minute.
		give := time.Now().Add(30 * time.Second)
		for more := true; more; {
			more, err = b.Step(-1)
			if err != nil && busy(err) && time.Now().Before(give) {
				time.Sleep(50 * time.Millisecond)
				more, err = true, nil
			}
			if err != nil {
				b.Finish()
				return err
			}
		}
		return b.Finish()
	}); err != nil {
		return err
	}
	// Everything went through the WAL, which stays as big as that until
	// it's cut. An app that's reading can put it off; the restore is done.
	conn.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	return nil
}

func busy(err error) bool {
	var se *sqlite.Error
	if !errors.As(err, &se) {
		return false
	}
	code := se.Code() & 0xff
	return code == sqlite3.SQLITE_BUSY || code == sqlite3.SQLITE_LOCKED
}

func ident(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }

// sizesUpTo is the biggest database whose tables are measured: that reads
// the whole file.
const sizesUpTo = 256 << 20

// fileTables lists a database's tables and views, with how many rows each
// has, counted up to CountUpTo.
func fileTables(ctx context.Context, file string) ([]Table, error) {
	conn, done, err := open(ctx, file, false)
	if err != nil {
		return nil, err
	}
	defer done()
	return tablesIn(ctx, conn)
}

func tablesIn(ctx context.Context, conn *sql.Conn) ([]Table, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	rows, err := conn.QueryContext(ctx, `SELECT name, type FROM pragma_table_list
		WHERE schema = 'main' AND type IN ('table','view','virtual') AND name NOT LIKE 'sqlite\_%' ESCAPE '\' ORDER BY name LIMIT 500`)
	if err != nil {
		return nil, fileError(err, "")
	}
	tables := []Table{}
	for rows.Next() {
		t := Table{Schema: "main"}
		if err := rows.Scan(&t.Name, &t.Kind); err != nil {
			rows.Close()
			return nil, err
		}
		if t.Kind == "virtual" {
			t.Kind = "table"
		}
		tables = append(tables, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fileError(err, "")
	}
	counting, stop := context.WithTimeout(ctx, 8*time.Second)
	defer stop()
	for i, t := range tables {
		if t.Kind != "table" {
			continue
		}
		var n int64
		if conn.QueryRowContext(counting, fmt.Sprintf(`SELECT count(*) FROM (SELECT 1 FROM %s LIMIT %d)`, ident(t.Name), CountUpTo+1)).Scan(&n) == nil {
			tables[i].Rows, tables[i].More = min(n, CountUpTo), n > CountUpTo
		}
	}
	// Sizes are nice to have, so a failure leaves them out.
	var whole int64
	if conn.QueryRowContext(ctx, `SELECT page_count * page_size FROM pragma_page_count, pragma_page_size`).Scan(&whole) != nil || whole > sizesUpTo {
		return tables, nil
	}
	sized, err := conn.QueryContext(ctx, `SELECT s.tbl_name, sum(d.pgsize) FROM dbstat d JOIN sqlite_schema s ON s.name = d.name WHERE d.aggregate = TRUE GROUP BY s.tbl_name`)
	if err != nil {
		return tables, nil
	}
	defer sized.Close()
	for sized.Next() {
		var name string
		var n int64
		if sized.Scan(&name, &n) != nil {
			break
		}
		if i := slices.IndexFunc(tables, func(t Table) bool { return t.Name == name }); i >= 0 {
			tables[i].Bytes = n
		}
	}
	return tables, nil
}

// fileRows reads a page of a table's rows, as Rows does. The file is open
// for reading alone, so a filter can't change anything.
func fileRows(ctx context.Context, req workerRequest) (*Page, error) {
	start := time.Now()
	conn, done, err := open(ctx, req.File, false)
	if err != nil {
		return nil, err
	}
	defer done()
	tables, err := tablesIn(ctx, conn)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(tables, func(t Table) bool { return t.Name == req.Table })
	if i < 0 {
		return nil, fmt.Errorf("there's no table %s", req.Table)
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	page := &Page{Table: tables[i], Offset: max(req.Offset, 0), Limit: min(max(req.Limit, 1), 200), Rows: [][]*string{}, Refs: map[string]Ref{},
		Where: strings.TrimSpace(req.Where)}
	type column struct {
		name, declared string
		key            int
	}
	var cols []column
	meta, err := conn.QueryContext(ctx, `SELECT name, type, pk FROM pragma_table_xinfo(?) WHERE hidden <> 1 ORDER BY cid`, req.Table)
	if err != nil {
		return nil, fileError(err, "")
	}
	for meta.Next() {
		var c column
		if err := meta.Scan(&c.name, &c.declared, &c.key); err != nil {
			meta.Close()
			return nil, err
		}
		cols = append(cols, c)
	}
	if err := meta.Err(); err != nil {
		return nil, fileError(err, "")
	}
	keys := map[int]string{}
	var list []string
	for _, c := range cols {
		if c.key > 0 {
			keys[c.key] = c.name
		}
		// The + gives a date's text as it's stored; without it the driver
		// reads it as a time and writes it another way.
		list = append(list, "+"+ident(c.name))
		page.Columns = append(page.Columns, Column{Name: c.name, Type: typeName(c.declared)})
	}
	for n := 1; n <= len(keys); n++ {
		page.Key = append(page.Key, keys[n])
	}
	// Single-column foreign keys, so a value can link to its row. One that
	// names no column points to the other table's primary key.
	refs, err := conn.QueryContext(ctx, `SELECT f."from", f."table", coalesce(f."to", (SELECT name FROM pragma_table_info(f."table") WHERE pk = 1), '')
		FROM pragma_foreign_key_list(?) f GROUP BY f.id HAVING count(*) = 1`, req.Table)
	if err == nil {
		for refs.Next() {
			var from, table, to string
			if refs.Scan(&from, &table, &to) == nil && to != "" {
				page.Refs[from] = Ref{Schema: "main", Table: table, Column: to}
			}
		}
		refs.Close()
	}
	order := ""
	switch {
	case req.Sort != "" && slices.ContainsFunc(cols, func(c column) bool { return c.name == req.Sort }):
		page.Sort, page.Desc = req.Sort, req.Desc
		order = " ORDER BY " + ident(req.Sort) + " ASC NULLS LAST"
		if req.Desc {
			order = " ORDER BY " + ident(req.Sort) + " DESC NULLS LAST"
		}
	case len(page.Key) > 0:
		var by []string
		for _, k := range page.Key {
			by = append(by, ident(k))
		}
		order = " ORDER BY " + strings.Join(by, ", ")
	}
	filter := ""
	if page.Where != "" {
		if len(statements("SELECT ("+page.Where+"\n)")) != 1 {
			return nil, &QueryError{Message: "A filter is one condition, so it can't have a semicolon."}
		}
		// The line break ends a comment the filter may end with.
		filter = " WHERE (" + page.Where + "\n)"
	}
	if len(cols) == 0 {
		return page, nil
	}
	res, err := results(ctx, conn, fmt.Sprintf(`SELECT %s FROM %s%s%s LIMIT %d OFFSET %d`, strings.Join(list, ", "), ident(req.Table), filter, order, page.Limit, page.Offset), page.Limit)
	if err != nil {
		return nil, fileError(err, "")
	}
	page.Rows = res.Rows
	var n int64
	if conn.QueryRowContext(ctx, fmt.Sprintf(`SELECT count(*) FROM (SELECT 1 FROM %s%s LIMIT %d)`, ident(req.Table), filter, CountUpTo+1)).Scan(&n) == nil {
		page.Count, page.More = min(n, CountUpTo), n > CountUpTo
	}
	page.MS = time.Since(start).Milliseconds()
	return page, nil
}

// typeName is a column's type as its table declares it, in lower case.
func typeName(declared string) string {
	if declared == "" {
		return "any"
	}
	return strings.ToLower(declared)
}

// results runs one statement and collects its rows.
func results(ctx context.Context, conn *sql.Conn, stmt string, maxRows int) (Result, error) {
	res := Result{Rows: [][]*string{}}
	rows, err := conn.QueryContext(ctx, stmt)
	if err != nil {
		return res, err
	}
	defer rows.Close()
	types, err := rows.ColumnTypes()
	if err != nil {
		return res, err
	}
	for _, t := range types {
		res.Columns = append(res.Columns, Column{Name: t.Name(), Type: typeName(t.DatabaseTypeName())})
	}
	vals, into := make([]any, len(types)), make([]any, len(types))
	for i := range vals {
		into[i] = &vals[i]
	}
	for rows.Next() {
		if len(res.Rows) >= maxRows {
			res.Truncated = true
			break // a statement that writes has written everything by now
		}
		if err := rows.Scan(into...); err != nil {
			return res, err
		}
		row := make([]*string, len(vals))
		for i, v := range vals {
			row[i] = cellOf(v)
		}
		res.Rows = append(res.Rows, row)
	}
	return res, rows.Err()
}

// cellOf writes a value as the dashboard shows it: a blob as Postgres
// writes a bytea, cut short with its whole size after it.
func cellOf(v any) *string {
	var s string
	switch v := v.(type) {
	case nil:
		return nil
	case int64:
		s = strconv.FormatInt(v, 10)
	case float64:
		s = strconv.FormatFloat(v, 'g', -1, 64)
	case string:
		s = clip(strings.ToValidUTF8(v, "\uFFFD"))
	case []byte:
		s = `\x` + hex.EncodeToString(v[:min(len(v), 64)])
		if len(v) > 64 {
			s += fmt.Sprintf("…(%d bytes)", len(v))
		}
	case time.Time:
		s = v.Format("2006-01-02 15:04:05.999999999-07:00")
		s = strings.TrimSuffix(s, "+00:00")
	default:
		s = clip(fmt.Sprint(v))
	}
	return &s
}

// fileQuery runs SQL in a database. Several statements run in one
// transaction, unless the SQL begins its own or has one that can't be in
// one, so an error part way changes nothing.
func fileQuery(ctx context.Context, file, text string) (*QueryOutcome, error) {
	conn, done, err := open(ctx, file, true)
	if err != nil {
		return nil, err
	}
	defer done()
	start := time.Now()
	stmts := statements(text)
	out := &QueryOutcome{Results: []Result{}}
	wrap := len(stmts) > 1 && !slices.ContainsFunc(stmts, func(s statement) bool {
		switch s.words[0] {
		case "BEGIN", "COMMIT", "END", "ROLLBACK", "SAVEPOINT", "RELEASE", "VACUUM", "PRAGMA":
			return true
		}
		return false
	})
	fail := func(err error, s statement) (*QueryOutcome, error) {
		var qe *QueryError
		if !errors.As(fileError(err, s.text), &qe) {
			return nil, err
		}
		if qe.Position == 0 && len(stmts) > 1 {
			qe.Position = 1
		}
		qe.Partial = !wrap && len(out.Results) > 0
		if qe.Position > 0 {
			qe.Position += utf8.RuneCountInString(text[:s.at])
		}
		out.Error, out.MS = qe, time.Since(start).Milliseconds()
		return out, nil
	}
	if wrap {
		if _, err := conn.ExecContext(ctx, "BEGIN"); err != nil {
			return fail(err, stmts[0])
		}
		defer conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK") // does nothing after the COMMIT
	}
	for _, s := range stmts {
		res, err := runStatement(ctx, conn, s)
		if err != nil {
			return fail(err, s)
		}
		out.Results = append(out.Results, res)
	}
	if wrap {
		if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
			return fail(err, stmts[len(stmts)-1])
		}
	}
	out.MS = time.Since(start).Milliseconds()
	return out, nil
}

func runStatement(ctx context.Context, conn *sql.Conn, s statement) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	if len(s.words) == 1 && s.words[0] == "VACUUM" {
		// VACUUM alone attaches a temporary file of its own.
		sqlite.Limit(conn, sqlite3.SQLITE_LIMIT_ATTACHED, 1)
		defer sqlite.Limit(conn, sqlite3.SQLITE_LIMIT_ATTACHED, 0)
	}
	var before, after int64
	conn.QueryRowContext(ctx, `SELECT total_changes()`).Scan(&before)
	res, err := results(ctx, conn, s.text, MaxRows)
	if err != nil {
		return res, err
	}
	verb := s.verb()
	switch verb {
	case "INSERT", "REPLACE", "UPDATE", "DELETE":
		// What triggers changed isn't counted, as in Postgres.
		conn.QueryRowContext(ctx, `SELECT changes(), total_changes()`).Scan(&after, new(int64))
		if verb == "REPLACE" {
			verb = "INSERT"
		}
		res.Tag = fmt.Sprintf("%s %d", verb, after)
	default:
		res.Tag = verb
		if len(res.Columns) > 0 {
			res.Tag = fmt.Sprintf("SELECT %d", len(res.Rows))
		}
	}
	return res, nil
}

// A statement is one of those in some SQL: where it starts, in bytes, and
// its bare words, in capitals, outside any brackets.
type statement struct {
	text  string
	at    int
	words []string
}

// verb is what the statement does: SELECT, INSERT, CREATE TABLE.
func (s statement) verb() string {
	switch s.words[0] {
	case "WITH":
		for _, w := range s.words[1:] {
			switch w {
			case "SELECT", "INSERT", "REPLACE", "UPDATE", "DELETE":
				return w
			}
		}
	case "CREATE", "DROP", "ALTER":
		for _, w := range s.words[1:] {
			switch w {
			case "TABLE", "INDEX", "VIEW", "TRIGGER":
				return s.words[0] + " " + w
			}
		}
	}
	return s.words[0]
}

// trigger reports whether the statement makes a trigger, whose body has
// statements of its own in it.
func (s statement) trigger() bool {
	w := s.words
	if len(w) > 0 && w[0] == "EXPLAIN" {
		w = w[1:]
	}
	if len(w) > 2 && (w[1] == "TEMP" || w[1] == "TEMPORARY") {
		w = append([]string{w[0]}, w[2:]...)
	}
	return len(w) > 1 && w[0] == "CREATE" && w[1] == "TRIGGER"
}

// statements splits SQL at the semicolons that end its statements: not those
// in a string, a comment, a quoted name or a trigger's body.
func statements(text string) []statement {
	var out []statement
	s := statement{at: -1}
	depth, body := 0, false
	end := func(at int) {
		if s.at >= 0 && len(s.words) > 0 {
			s.text = strings.TrimSpace(text[s.at:at])
			out = append(out, s)
		}
		s, depth, body = statement{at: -1}, 0, false
	}
	isWord := func(c byte) bool {
		return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
	}
	last := "" // the token before, to see a trigger's final "; END"
	for i := 0; i < len(text); {
		c := text[i]
		start := i
		skipTo := func(end string, from int) {
			if n := strings.Index(text[from:], end); n >= 0 {
				i = from + n + len(end)
			} else {
				i = len(text)
			}
		}
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f':
			i++
			continue
		case strings.HasPrefix(text[i:], "--"):
			skipTo("\n", i)
			continue
		case strings.HasPrefix(text[i:], "/*"):
			skipTo("*/", i+2)
			continue
		case c == ';':
			i++
			if s.trigger() && last != "; END" {
				body, last = true, ";"
				continue
			}
			end(start)
			last = ""
			continue
		case c == '\'' || c == '"' || c == '`':
			skipTo(string(c), i+1)
			last = "quoted"
		case c == '[':
			skipTo("]", i+1)
			last = "quoted"
		case isWord(c):
			for i < len(text) && isWord(text[i]) {
				i++
			}
			word := strings.ToUpper(text[start:i])
			if body && last == ";" && word == "END" {
				last = "; END"
			} else {
				last = word
			}
			if depth == 0 && len(s.words) < 200 {
				s.words = append(s.words, word)
			}
		default:
			if c == '(' {
				depth++
			} else if c == ')' && depth > 0 {
				depth--
			}
			i++
			last = string(c)
			if len(s.words) == 0 {
				// Nothing starts with a symbol; SQLite says so itself.
				s.words = append(s.words, string(c))
			}
		}
		if s.at < 0 {
			s.at = start
		}
	}
	end(len(text))
	return out
}

var (
	errorCode = regexp.MustCompile(` \(\d+\)$`)
	errorNear = regexp.MustCompile(`near "([^"]+)"|no such (?:column|function|table): ([^\s]+)`)
)

// fileError says what SQLite said about some SQL, in its own words but
// without the driver's, and where in the SQL, when that's plain to see.
func fileError(err error, stmt string) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return &QueryError{Message: "It took too long, so it was stopped."}
	}
	var se *sqlite.Error
	if !errors.As(err, &se) || damaged(err) {
		return err
	}
	msg := errorCode.ReplaceAllString(se.Error(), "")
	for _, p := range []string{"SQL logic error: ", "constraint failed: "} {
		msg = strings.TrimPrefix(msg, p)
	}
	switch {
	case busy(err):
		return &QueryError{Message: "The app is writing to the database and didn't finish in time. Try again."}
	case strings.Contains(msg, "too many attached databases"):
		return &QueryError{Message: "ATTACH and VACUUM INTO are off here: a query reaches its own database only."}
	case se.Code()&0xff == sqlite3.SQLITE_TOOBIG:
		return &QueryError{Message: "A value is bigger than the 64 MB Pier reads."}
	}
	qe := &QueryError{Message: msg}
	if m := errorNear.FindStringSubmatch(msg); m != nil && stmt != "" {
		word := m[1] + m[2]
		if at := strings.Index(stmt, word); at >= 0 && strings.Count(stmt, word) == 1 {
			qe.Position = utf8.RuneCountInString(stmt[:at]) + 1
		}
	}
	return qe
}
