package store

import (
	"context"
	"time"
)

// Record ownership before invoking Docker. The record outlives an expired
// deployment until both its container and tagged image are gone.
func (s *Store) TrackApp(ctx context.Context, id, name string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO app_resources(deployment,name) VALUES(?,?)", id, name)
	return err
}
func (s *Store) ForgetApp(ctx context.Context, name string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM app_resources WHERE name=?", name)
	return err
}
func (s *Store) InterruptAppBuilds(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE deployments SET status='failed',error='Pier restarted during application deployment' WHERE status='building' AND id IN (SELECT deployment FROM app_resources)`)
	return err
}
func (s *Store) UnusedApps(ctx context.Context) ([]string, error) {
	return s.appNames(ctx, `SELECT r.name FROM app_resources r LEFT JOIN deployments d ON d.id=r.deployment WHERE d.id IS NULL OR d.status='failed'`)
}

// idleApp is true for a built deployment d that nothing active serves. Only
// live production (custom domains follow production's alias) and the active
// preview of each branch stay running: every replaced production deployment,
// every deployment that once served production, and every older preview on a
// branch is superseded and killed immediately once a new deployment takes over.
// Images stay on disk, so a rollback or a visit can start one again.
const idleApp = `d.status='ready'
	AND NOT EXISTS(SELECT 1 FROM aliases a WHERE a.deployment_id=d.id)
	AND (d.target='production' OR d.keep_history=1 OR EXISTS(SELECT 1 FROM deployments n WHERE n.project=d.project AND n.branch=d.branch
		AND n.status='ready' AND (n.created_at>d.created_at OR (n.created_at=d.created_at AND n.id>d.id))))`

// IdleApps lists the containers of superseded deployments, which can be
// stopped: in one project or, with project empty, in all of them. Their
// images stay, so a rollback or a promote can start one again.
func (s *Store) IdleApps(ctx context.Context, project string) ([]string, error) {
	return s.appNames(ctx, `SELECT r.name FROM app_resources r JOIN deployments d ON d.id=r.deployment
		WHERE (?='' OR d.project=?) AND `+idleApp+` ORDER BY r.name`, project, project)
}

// Sleeper is an application container that may sleep while nobody visits
// it: a superseded deployment's, or a preview's that only its own address or
// its branch's serves. Only live production stays awake indefinitely.
type Sleeper struct {
	Name       string
	Deployment string
	Ready      time.Time // when its build finished
	Superseded bool      // nothing needs it; a preview has an address that does
}

// Sleepers lists the containers that may sleep, in one project or, with
// project empty, in all of them. A preview that production was promoted to
// is production's, and stays awake while it serves production.
func (s *Store) Sleepers(ctx context.Context, project string) ([]Sleeper, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT r.name, d.id, d.created_at+d.build_ms, `+idleApp+` FROM app_resources r JOIN deployments d ON d.id=r.deployment
		WHERE (?='' OR d.project=?) AND d.status='ready' AND (`+idleApp+` OR (d.target='preview'
			AND NOT EXISTS(SELECT 1 FROM aliases a WHERE a.deployment_id=d.id AND a.kind<>'branch')))
		ORDER BY r.name`, project, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Sleeper
	for rows.Next() {
		var z Sleeper
		var ready int64
		if err := rows.Scan(&z.Name, &z.Deployment, &ready, &z.Superseded); err != nil {
			return nil, err
		}
		z.Ready = time.UnixMilli(ready)
		out = append(out, z)
	}
	return out, rows.Err()
}

func (s *Store) appNames(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}
