package database

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"pier/internal/apphost"
	"pier/internal/store"
)

// A project with SQLite has no server: each database is a file in a folder
// of its own, which the containers it serves see at /data/<name>. It takes
// no memory and only the disk its data needs. It can be linked, browsed,
// backed up and restored like a database on a server; memory, external URLs
// and tunnels are a server's alone.

// fileName is a SQLite database's file, in its folder.
const fileName = "data.db"

// appPath is where an app finds a database's file.
func appPath(name string) string { return "/data/" + name + "/" + fileName }

// pathVariable is the variable that has a SQLite database's path, beside
// the one with its URL, as not every library reads a file: URL.
// DATABASE_URL has DATABASE_PATH.
func pathVariable(variable string) string {
	return strings.TrimSuffix(variable, "_URL") + "_PATH"
}

func (m *Manager) folder(project, name string) string { return filepath.Join(m.Files, project, name) }

func (m *Manager) file(project, name string) string {
	return filepath.Join(m.folder(project, name), fileName)
}

// isSQLite reports whether a project's database is SQLite, or ErrNone.
func (m *Manager) isSQLite(ctx context.Context, project string) (bool, error) {
	d, err := m.Store.Database(ctx, project)
	if errors.Is(err, store.ErrNotFound) {
		return false, ErrNone
	}
	return d.Engine == store.SQLite, err
}

// CreateSQLite gives a project SQLite: a file for production and one for
// previews. If either fails, nothing is left behind.
func (m *Manager) CreateSQLite(ctx context.Context, project, by string) error {
	if m.Files == "" {
		return errors.New("this server has nowhere to keep SQLite databases")
	}
	unlock := m.lock(project)
	defer unlock()
	if err := m.Store.CreateDatabase(ctx, store.Database{Project: project, Engine: store.SQLite, CreatedAt: m.now(), CreatedBy: by}); err != nil {
		return err
	}
	for _, first := range firstDatabases {
		if err := m.add(ctx, project, first, by); err != nil {
			m.removeFiles(project, "")
			m.Store.DeleteDatabase(context.WithoutCancel(ctx), project)
			return err
		}
	}
	m.Store.RecordEvent(context.WithoutCancel(ctx), project, "Added a SQLite database", "One for production and one for previews.", "", by)
	return nil
}

// makeFile makes a database's folder, open to whichever user the app runs
// as, and its file. Only Pier can reach the folders above it.
func (m *Manager) makeFile(ctx context.Context, project, name string) error {
	dir := m.folder(project, name)
	// One that's there already was kept because its last backup failed, so
	// it isn't written over.
	if exists(dir) {
		if err := m.setAside(project, name); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o777); err != nil {
		return err
	}
	if _, err := m.onWorker(ctx, workerRequest{Op: opCreate, File: m.file(project, name)}); err != nil {
		m.removeFiles(project, name)
		return err
	}
	return nil
}

// removeFiles deletes a database's folder, or with no name the project's.
// What an app kept there in a folder of its own is the app's user's, so
// Pier may not be allowed to delete it: then the rest goes and that is
// moved out of the way.
func (m *Manager) removeFiles(project, name string) error {
	dir := filepath.Join(m.Files, project, name)
	err := os.RemoveAll(dir)
	if err == nil {
		return nil
	}
	if m.setAside(project, name) != nil {
		return err
	}
	m.Log.Warn("an app left files only root can delete beside its database; they're in "+leftFolder, "project", project, "err", err)
	return nil
}

// leftFolder is where folders go that Pier couldn't delete.
const leftFolder = ".left"

func (m *Manager) setAside(project, name string) error {
	aside := filepath.Join(m.Files, leftFolder, project+"-"+name+"-"+m.now().UTC().Format("20060102-150405.000"))
	if err := os.MkdirAll(filepath.Dir(aside), 0o700); err != nil {
		return err
	}
	return os.Rename(filepath.Join(m.Files, project, name), aside)
}

// mount is the folder a container needs for one of a project's databases.
func (m *Manager) mount(project, name string) (apphost.Mount, error) {
	dir, err := filepath.Abs(m.folder(project, name))
	if err != nil {
		return apphost.Mount{}, err
	}
	if _, err := os.Stat(dir); err != nil {
		return apphost.Mount{}, fmt.Errorf("%s's folder is missing from this server: %w", name, err)
	}
	return apphost.Mount{Source: dir, Target: filepath.Dir(appPath(name))}, nil
}

// fileStatus fills in the sizes of a project's SQLite databases, each with
// the files SQLite keeps beside it.
func (m *Manager) fileStatus(st *Status) {
	st.Version, st.Host, st.Port, st.MaxConns = "", "", "", 0
	for i, d := range st.Databases {
		for _, beside := range []string{"", "-wal", "-journal"} {
			if fi, err := os.Lstat(m.file(d.Project, d.Name) + beside); err == nil && fi.Mode().IsRegular() {
				st.Databases[i].Bytes += fi.Size()
			} else if beside == "" {
				st.Problem = d.Name + "'s file is gone. Its app may have deleted it; restore a backup to bring it back."
			}
		}
		st.DataBytes += st.Databases[i].Bytes
	}
	st.DiskBytes = st.DataBytes
}

// onFile asks a worker about one of a project's SQLite databases, by name;
// empty is the one production uses, or the first.
func (m *Manager) onFile(ctx context.Context, project, name string, req workerRequest) (workerAnswer, error) {
	d, err := m.pick(ctx, project, name)
	if err != nil {
		return workerAnswer{}, err
	}
	req.File = m.file(project, d.Name)
	return m.onWorker(ctx, req)
}

// errDamaged means a worker couldn't read the file as a database.
var errDamaged = errors.New("its file is damaged")

// onWorker runs one request in a process of its own. It has none of
// pierd's environment, which can hold secrets.
func (m *Manager) onWorker(ctx context.Context, req workerRequest) (workerAnswer, error) {
	var ans workerAnswer
	command := m.Worker
	if command == nil {
		self, err := os.Executable()
		if err != nil {
			return ans, err
		}
		command = []string{self, WorkerCommand}
	}
	file, err := filepath.Abs(req.File)
	if err != nil {
		return ans, err
	}
	req.File = file
	in, err := json.Marshal(req)
	if err != nil {
		return ans, err
	}
	// A query stops itself after QueryTimeout; this is for one that can't.
	within := 10 * time.Minute
	if req.Op == opTables || req.Op == opRows || req.Op == opQuery {
		within = QueryTimeout + 15*time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, within)
	defer cancel()
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Env = []string{"TMPDIR=" + os.TempDir()}
	cmd.Stdin = bytes.NewReader(in)
	var out bytes.Buffer
	said := &lastBytes{}
	cmd.Stdout, cmd.Stderr = &out, said
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ans, &QueryError{Message: "It took too long, so it was stopped."}
		}
		m.Log.Warn("sqlite worker", "op", req.Op, "file", req.File, "err", err, "said", said.String())
		return ans, errors.New("reading the database stopped part way; its file may be damaged, or the app may have changed it at that moment")
	}
	if err := json.Unmarshal(out.Bytes(), &ans); err != nil {
		return ans, fmt.Errorf("read the worker's answer: %w", err)
	}
	switch {
	case ans.Query != nil:
		return ans, ans.Query
	case ans.Damaged:
		return ans, fmt.Errorf("%w: %s", errDamaged, ans.Error)
	case ans.Error != "":
		return ans, errors.New(ans.Error)
	}
	return ans, nil
}

// lastBytes keeps the end of what a worker prints.
type lastBytes struct{ b []byte }

func (l *lastBytes) Write(p []byte) (int, error) {
	l.b = append(l.b, p...)
	if len(l.b) > 4096 {
		l.b = l.b[len(l.b)-4096:]
	}
	return len(p), nil
}

func (l *lastBytes) String() string { return strings.TrimSpace(string(l.b)) }

// Copy writes a copy of one of a project's SQLite databases, as it is now,
// to a new file, and returns the file, which the caller removes.
func (m *Manager) Copy(ctx context.Context, project, name string) (string, error) {
	if lite, err := m.isSQLite(ctx, project); err != nil {
		return "", err
	} else if !lite {
		return "", errors.New("only SQLite can be copied as a file; download one of its backups instead")
	}
	if err := os.MkdirAll(m.Backups, 0o700); err != nil {
		return "", err
	}
	return m.snapshot(ctx, project, name, m.Backups)
}

// snapshot copies a database into a new file in dir.
func (m *Manager) snapshot(ctx context.Context, project, name, dir string) (string, error) {
	tmp, err := os.CreateTemp(dir, ".copy-")
	if err != nil {
		return "", err
	}
	tmp.Close()
	// SQLite writes to a file that's there if it's empty.
	if _, err := m.onFile(ctx, project, name, workerRequest{Op: opCopy, Copy: tmp.Name()}); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

// copyTo writes a copy of a database to path, compressed. asIs takes the
// file's bytes when it's too damaged for SQLite to copy.
func (m *Manager) copyTo(ctx context.Context, project, name, path string, asIs bool) (int64, error) {
	from := ""
	copied, err := m.snapshot(ctx, project, name, filepath.Dir(path))
	switch {
	case err == nil:
		defer os.Remove(copied)
		from = copied
	case errors.Is(err, errDamaged) && asIs:
		from = m.file(project, name)
	default:
		return 0, err
	}
	return compress(from, path)
}

// compress writes a gzip of from to path, whole or not at all.
func compress(from, path string) (int64, error) {
	src, err := os.OpenFile(from, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return 0, err
	}
	defer src.Close()
	if fi, err := src.Stat(); err != nil {
		return 0, err
	} else if !fi.Mode().IsRegular() {
		return 0, errors.New("the database's file was replaced by something that isn't a file")
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".dump-")
	if err != nil {
		return 0, err
	}
	defer os.Remove(tmp.Name())
	zip := gzip.NewWriter(tmp)
	_, err = io.Copy(zip, src)
	if cerr := zip.Close(); err == nil {
		err = cerr
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return 0, err
	}
	fi, err := os.Stat(tmp.Name())
	if err != nil {
		return 0, err
	}
	return fi.Size(), os.Rename(tmp.Name(), path)
}

// restoreCopy puts a backup's data in place of a database's. The caller
// holds the project's lock.
func (m *Manager) restoreCopy(ctx context.Context, project, name string, backup io.Reader) error {
	zip, err := gzip.NewReader(backup)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(m.projectDir(project), ".restore-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, zip)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	_, err = m.onFile(ctx, project, name, workerRequest{Op: opRestore, Copy: tmp.Name()})
	return err
}

// deleteFiles removes a project's SQLite databases, after a last backup of
// each.
func (m *Manager) deleteFiles(ctx context.Context, project, by string) error {
	if _, err := m.BackupAll(ctx, project, store.BackupBeforeDelete, by); err != nil {
		return fmt.Errorf("the backup before deleting failed, so the database is still here: %w", err)
	}
	unlock := m.lock(project)
	defer unlock()
	if err := m.removeFiles(project, ""); err != nil {
		return err
	}
	if err := m.Store.DeleteDatabase(ctx, project); err != nil {
		return err
	}
	m.Store.RecordEvent(context.WithoutCancel(ctx), project, "Deleted the database", "A last backup was kept.", "", by)
	return nil
}

// purgeFiles is Purge for a project that had SQLite: its rows are gone, so
// its databases are the folders it left.
func (m *Manager) purgeFiles(ctx context.Context, project, name string) error {
	dir, err := m.keepBackups(project, name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	folders, err := os.ReadDir(filepath.Join(m.Files, project))
	if err != nil {
		return err
	}
	for _, f := range folders {
		file := m.file(project, f.Name())
		if _, err := os.Lstat(file); errors.Is(err, os.ErrNotExist) {
			continue
		}
		last := filepath.Join(dir, "last-"+f.Name())
		_, err := m.onWorker(ctx, workerRequest{Op: opCopy, File: file, Copy: last + ".db"})
		if err == nil {
			_, err = compress(last+".db", last+store.SQLiteBackup)
		} else if errors.Is(err, errDamaged) {
			_, err = compress(file, last+store.SQLiteBackup)
		}
		os.Remove(last + ".db")
		if err != nil {
			return fmt.Errorf("the last backup failed, so the database was kept: %w", err)
		}
	}
	return m.removeFiles(project, "")
}
