package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"
	"time"

	"pier/internal/names"
)

// Project is a project and how it's built. Empty build fields mean "what
// Pier detects": only what the owner sets overrides detection.
type Project struct {
	// Key is what everything that belongs to the project is filed under: its
	// rows, containers, volumes, sealed values, backups and telemetry. It's
	// the name the project was made with and never changes, so a rename moves
	// none of those. Only Name is ever shown, and only Name can change.
	Key              string    `json:"-"`
	Name             string    `json:"name"`
	CreatedAt        time.Time `json:"created_at"`
	ProductionBranch string    `json:"production_branch"` // empty: the server's default
	Repo             string    `json:"repo"`              // owner/repo on GitHub; empty for CLI only
	Build            Build     `json:"build"`
	Runtime          Runtime   `json:"runtime"`
	RolledBackFrom   string    `json:"rolled_back_from"` // what production served before a rollback; empty if not rolled back
	Subdomain        string    `json:"subdomain"`        // production's name under the base domain; empty: the project's name
}

// Label is the name production's address has under the base domain.
// Previews keep the project's name.
func (p Project) Label() string {
	if p.Subdomain != "" {
		return p.Subdomain
	}
	return p.Name
}

// Build is the owner's overrides of what Pier detects.
type Build struct {
	Root    string `json:"root"`    // the folder to build in, relative to the project
	Preset  string `json:"preset"`  // "", static, vite, server or dockerfile
	Install string `json:"install"` // install command
	Command string `json:"command"` // build command
	Output  string `json:"output"`  // the folder that's served
	// AlwaysBuild builds every push. Without it, a project built from a
	// folder of its repository skips a push that changes nothing it builds
	// from.
	AlwaysBuild bool `json:"always_build"`
}

// Runtime is the owner's container runtime overrides for server apps.
// MemoryMB 0 uses Pier's default cap, negative disables the cap, positive sets MB.
type Runtime struct {
	StartCommand string  `json:"start_command"`
	HealthPath   string  `json:"health_path"`
	HealthOff    bool    `json:"health_off"` // check only that the process runs, without a request
	MemoryMB     int     `json:"memory_mb"`
	CPUs         float64 `json:"cpus"`
}

// ErrExists means a project with that name already exists.
var ErrExists = errors.New("already exists")

// ErrBuilding means a project cannot be deleted while a build is running.
var ErrBuilding = errors.New("build in progress")

const projectCols = `name, title, created_at, production_branch, repo, root_dir, preset, install_cmd, build_cmd, output_dir, start_cmd, health_path, memory_mb, cpus, rolled_back_from, always_build, subdomain, health_off`

func scanProject(sc interface{ Scan(...any) error }) (Project, error) {
	var p Project
	var created int64
	err := sc.Scan(&p.Key, &p.Name, &created, &p.ProductionBranch, &p.Repo,
		&p.Build.Root, &p.Build.Preset, &p.Build.Install, &p.Build.Command, &p.Build.Output,
		&p.Runtime.StartCommand, &p.Runtime.HealthPath, &p.Runtime.MemoryMB, &p.Runtime.CPUs, &p.RolledBackFrom, &p.Build.AlwaysBuild, &p.Subdomain, &p.Runtime.HealthOff)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	p.CreatedAt = time.UnixMilli(created)
	return p, err
}

// CreateProject adds a project. It fails with ErrExists if another project
// has the name, and ErrTaken if one has it as its address.
func (s *Store) CreateProject(ctx context.Context, p Project) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := insertProject(ctx, tx, p); err != nil {
		return err
	}
	return tx.Commit()
}

// insertProject adds a project's row and returns the key it's filed under.
func insertProject(ctx context.Context, tx *sql.Tx, p Project) (string, error) {
	var named, addressed int
	if err := tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM projects WHERE title=?), (SELECT COUNT(*) FROM projects WHERE subdomain=?)`, p.Name, p.Name).Scan(&named, &addressed); err != nil {
		return "", err
	}
	if named > 0 {
		return "", ErrExists
	}
	if addressed > 0 {
		return "", ErrTaken
	}
	key, err := newKey(ctx, tx, p.Name)
	if err != nil {
		return "", err
	}
	// A name a project used to have is this project's from now on.
	if _, err := tx.ExecContext(ctx, `DELETE FROM former_names WHERE name=?`, p.Name); err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO projects(name, title, created_at, production_branch, repo, root_dir, preset, install_cmd, build_cmd, output_dir, start_cmd, health_path, memory_mb, cpus, always_build, health_off)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		key, p.Name, time.Now().UnixMilli(), p.ProductionBranch, p.Repo,
		p.Build.Root, p.Build.Preset, p.Build.Install, p.Build.Command, p.Build.Output,
		p.Runtime.StartCommand, p.Runtime.HealthPath, p.Runtime.MemoryMB, p.Runtime.CPUs, p.Build.AlwaysBuild, p.Runtime.HealthOff)
	return key, err
}

// newKey is the key a new project called name is filed under: the name
// itself, or the name and four characters when a project that has since been
// renamed is filed under it.
func newKey(ctx context.Context, tx *sql.Tx, name string) (string, error) {
	key := name
	for range 20 {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects WHERE name=?`, key).Scan(&n); err != nil {
			return "", err
		}
		if n == 0 {
			return key, nil
		}
		// A key is as long as a name may be, at most.
		key = strings.TrimRight(name[:min(len(name), 34)], "-") + "-" + strings.ToLower(rand.Text()[:4])
	}
	return "", errors.New("couldn't find a free key for " + name)
}

// Project returns one project, by its key.
func (s *Store) Project(ctx context.Context, key string) (Project, error) {
	return scanProject(s.db.QueryRowContext(ctx, `SELECT `+projectCols+` FROM projects WHERE name = ?`, key))
}

// FindProject returns the project called name: the one that has the name
// now, or else the one that had it before it was renamed, so links, git
// remotes and folders that still use the old name keep working until
// another project takes it.
func (s *Store) FindProject(ctx context.Context, name string) (Project, error) {
	p, err := scanProject(s.db.QueryRowContext(ctx, `SELECT `+projectCols+` FROM projects WHERE title = ?`, name))
	if !errors.Is(err, ErrNotFound) {
		return p, err
	}
	return scanProject(s.db.QueryRowContext(ctx, `SELECT `+projectCols+` FROM projects WHERE name = (SELECT project FROM former_names WHERE name = ?)`, name))
}

// PushProject is the key for a git push to the project called name. One
// that doesn't exist yet is made when its first branch lands, under the same
// name, so nothing is made here unless that key belongs to a project that
// has been renamed.
func (s *Store) PushProject(ctx context.Context, name string) (string, error) {
	p, err := s.FindProject(ctx, name)
	if err == nil {
		return p.Key, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return "", err
	}
	var addressed int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects WHERE subdomain=?`, name).Scan(&addressed); err != nil {
		return "", err
	}
	if addressed > 0 {
		return "", ErrTaken
	}
	if _, err := s.Project(ctx, name); errors.Is(err, ErrNotFound) {
		return name, nil
	} else if err != nil {
		return "", err
	}
	return s.EnsureProject(ctx, name)
}

// AllProjects lists every project, oldest first.
func (s *Store) AllProjects(ctx context.Context) ([]Project, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+projectCols+` FROM projects ORDER BY created_at, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Project
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ProjectNames maps every project's key to its name.
func (s *Store) ProjectNames(ctx context.Context) (map[string]string, error) {
	all, err := s.AllProjects(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(all))
	for _, p := range all {
		out[p.Key] = p.Name
	}
	return out, nil
}

// ProjectName is what the project filed under key is called now, or key
// itself when there's no such project any more.
func (s *Store) ProjectName(ctx context.Context, key string) string {
	var name string
	if err := s.db.QueryRowContext(ctx, `SELECT title FROM projects WHERE name = ?`, key).Scan(&name); err != nil || name == "" {
		return key
	}
	return name
}

// RenameProject calls a project something else. Its previews' addresses
// under base follow the name; production's does too when moveAddress says,
// and stays where it is otherwise. Deployments that exist keep their own
// addresses. The old name keeps finding the project until another takes it.
// A name another project goes by, as its name or its address, or whose
// address is a custom domain, is ErrTaken.
func (s *Store) RenameProject(ctx context.Context, key, name string, moveAddress bool, base string) (Project, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Project{}, err
	}
	defer tx.Rollback()
	p, err := scanProject(tx.QueryRowContext(ctx, `SELECT `+projectCols+` FROM projects WHERE name = ?`, key))
	if err != nil {
		return p, err
	}
	old := p.Name
	sub := p.Label()
	if moveAddress || sub == name {
		sub = ""
	}
	if err := addressFree(ctx, tx, key, name, names.Production(name, base)); err != nil {
		return p, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM former_names WHERE name=?`, name); err != nil {
		return p, err
	}
	if old != name {
		if _, err := tx.ExecContext(ctx, `INSERT INTO former_names(name, project, at) VALUES(?, ?, ?)`, old, key, time.Now().UnixMilli()); err != nil {
			return p, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE projects SET title=?, subdomain=? WHERE name=?`, name, sub, key); err != nil {
		return p, err
	}
	p.Name, p.Subdomain = name, sub
	if err := alignAliases(ctx, tx, p, base); err != nil {
		return p, err
	}
	return p, tx.Commit()
}

// addressFree is ErrTaken when another project goes by label, as its name
// or its address, or when host, the address it makes, is a custom domain's
// or another project's.
func addressFree(ctx context.Context, tx *sql.Tx, key, label, host string) error {
	var taken int
	err := tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM projects WHERE name<>? AND (title=? OR subdomain=?))
		+ (SELECT COUNT(*) FROM custom_domains WHERE host=? OR redirect=?)
		+ (SELECT COUNT(*) FROM aliases WHERE host=? AND project<>?)`, key, label, label, host, host, host, key).Scan(&taken)
	if err != nil {
		return err
	}
	if taken > 0 {
		return ErrTaken
	}
	return nil
}

// alignAliases gives a project's production and branch addresses the hosts
// they have under base with the project's name and address as they are now.
func alignAliases(ctx context.Context, tx *sql.Tx, p Project, base string) error {
	rows, err := tx.QueryContext(ctx, `SELECT host, kind, branch FROM aliases WHERE project=? ORDER BY updated_at DESC, host`, p.Key)
	if err != nil {
		return err
	}
	var all []Alias
	for rows.Next() {
		var a Alias
		if err := rows.Scan(&a.Host, &a.Kind, &a.Branch); err != nil {
			rows.Close()
			return err
		}
		all = append(all, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// A longer project name leaves less of a long branch name in the address,
	// so two branches can come to share one. The one that moved last has it.
	used := map[string]bool{}
	type move struct{ from, to string }
	var moves []move
	for _, a := range all {
		host := names.Production(p.Label(), base)
		if a.Kind == KindBranch {
			host = names.Branch(p.Name, a.Branch, base)
		}
		if used[host] {
			if _, err := tx.ExecContext(ctx, "DELETE FROM aliases WHERE host=?", a.Host); err != nil {
				return err
			}
			continue
		}
		used[host] = true
		if host != a.Host {
			moves = append(moves, move{a.Host, host})
		}
	}
	for _, m := range moves {
		if _, err := tx.ExecContext(ctx, "UPDATE aliases SET host=? WHERE host=?", m.to, m.from); err != nil {
			return err
		}
	}
	return nil
}

// SetProjectBuild changes a project's production branch and build overrides.
func (s *Store) SetProjectBuild(ctx context.Context, name, productionBranch string, b Build) error {
	p, err := s.Project(ctx, name)
	if err != nil {
		return err
	}
	return s.SetProjectSettings(ctx, name, productionBranch, b, p.Runtime)
}

// SetProjectSettings changes a project's production branch, build overrides, and runtime settings.
func (s *Store) SetProjectSettings(ctx context.Context, name, productionBranch string, b Build, rt Runtime) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE projects SET production_branch = ?, root_dir = ?, preset = ?, install_cmd = ?, build_cmd = ?, output_dir = ?, start_cmd = ?, health_path = ?, memory_mb = ?, cpus = ?, always_build = ?, health_off = ?
		WHERE name = ?`,
		productionBranch, b.Root, b.Preset, b.Install, b.Command, b.Output, rt.StartCommand, rt.HealthPath, rt.MemoryMB, rt.CPUs, b.AlwaysBuild, rt.HealthOff, name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetRolledBack records a rollback (from is what production served before
// it) or, with from empty, that production follows its builds again.
func (s *Store) SetRolledBack(ctx context.Context, name, from string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE projects SET rolled_back_from = ? WHERE name = ?`, from, name)
	return err
}

// DeleteProject removes a project and all of its database rows atomically,
// queuing every deployment's artifacts into cleanup_files so containers,
// images, logs, and saved sources are reclaimed cleanly even across restarts.
func (s *Store) DeleteProject(ctx context.Context, name string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM projects WHERE name = ?`, name).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return ErrNotFound
	}
	var building int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM deployments WHERE project = ? AND status = ?`, name, Building).Scan(&building); err != nil {
		return err
	}
	if building > 0 {
		return ErrBuilding
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO cleanup_files(id) SELECT id FROM deployments WHERE project = ?`, name); err != nil {
		return err
	}
	// Activity outlives the project, so it's filed under the name people
	// knew the project by from now on.
	after, err := activityName(ctx, tx, name)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE activity SET project=? WHERE project=?`, after, name); err != nil {
		return err
	}
	for _, stmt := range []string{
		`DELETE FROM aliases WHERE project = ?`,
		`DELETE FROM github_jobs WHERE project = ?`,
		`DELETE FROM github_repos WHERE project = ?`,
		`DELETE FROM custom_domains WHERE project = ?`,
		`DELETE FROM variables WHERE project = ?`,
		`DELETE FROM shared_links WHERE project = ?`,
		`DELETE FROM health WHERE project = ?`,
		`DELETE FROM job_runs WHERE project = ?`,
		`DELETE FROM jobs WHERE project = ?`,
		`DELETE FROM storage_buckets WHERE project = ?`,
		`DELETE FROM project_databases WHERE project = ?`,
		`DELETE FROM database_externals WHERE project = ?`,
		`DELETE FROM databases WHERE project = ?`,
		`DELETE FROM database_backups WHERE project = ?`,
		`DELETE FROM dashboards WHERE project = ?`,
		`DELETE FROM alert_incidents WHERE key IN (SELECT 'rule:' || id FROM alert_rules WHERE project = ?)`,
		`DELETE FROM alert_rule_incidents WHERE rule IN (SELECT id FROM alert_rules WHERE project = ?)`,
		`DELETE FROM alert_rules WHERE project = ?`,
		`DELETE FROM settings WHERE key = 'events_funnel:' || ?`,
		`DELETE FROM deployments WHERE project = ?`,
		`DELETE FROM projects WHERE name = ?`,
	} {
		if _, err := tx.ExecContext(ctx, stmt, name); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ActivityName is what a project's activity is filed under once the project
// is deleted: its name, or its key when that name is another project's key
// and would mix the two.
func (s *Store) ActivityName(ctx context.Context, key string) (string, error) {
	return activityName(ctx, s.db, key)
}

func activityName(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, key string) (string, error) {
	var name string
	err := db.QueryRowContext(ctx, `SELECT CASE WHEN EXISTS(SELECT 1 FROM projects o WHERE o.name=p.title AND o.name<>p.name) THEN p.name ELSE p.title END FROM projects p WHERE p.name=?`, key).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return name, err
}

// ErrTaken means another project, or a custom domain, already has that
// address.
var ErrTaken = errors.New("address taken")

// SetSubdomain renames production's address under the base domain: the
// project's own name when sub is empty. host is the address it becomes.
// Production's alias moves with it in the same transaction, so the router
// never serves both or neither. A name another project goes by, as its name
// or its address, or a custom domain's, is ErrTaken.
func (s *Store) SetSubdomain(ctx context.Context, project, sub, host string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	label, _, _ := strings.Cut(host, ".")
	if err := addressFree(ctx, tx, project, label, host); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, "UPDATE projects SET subdomain=? WHERE name=?", sub, project)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err = tx.ExecContext(ctx, "UPDATE aliases SET host=? WHERE project=? AND kind=?", host, project, KindProduction); err != nil {
		return err
	}
	return tx.Commit()
}
