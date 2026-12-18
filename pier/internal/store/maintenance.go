package store

import (
	"context"
	"fmt"
	"time"
)

// KeepProductionHistory is how many recent ready production (or promoted)
// deployments each project keeps when cleaning up old deployments.
const KeepProductionHistory = 3

// cleanupGrace keeps brand-new unreplaced previews and recent failed build logs
// around for a day before offering them for cleanup.
const cleanupGrace = 24 * time.Hour

// QueuePreviewCleanup first removes routing eligibility and records a durable
// filesystem job. A restart can finish a partially removed archive or tree.
// Replaced previews are eligible immediately; unreplaced previews with no
// branch alias and failed previews become eligible after cleanupGrace.
const disposablePreview = `target='preview' AND keep_history=0
	AND NOT EXISTS(SELECT 1 FROM aliases WHERE deployment_id=deployments.id)
	AND NOT EXISTS(SELECT 1 FROM projects WHERE rolled_back_from=deployments.id)
	AND ((status='ready' AND (
		created_at<?
		OR EXISTS(SELECT 1 FROM deployments n WHERE n.project=deployments.project AND n.branch=deployments.branch
			AND n.status='ready' AND (n.created_at>deployments.created_at OR (n.created_at=deployments.created_at AND n.id>deployments.id)))
	)) OR (status='failed' AND created_at<?))`

// disposableProduction matches old production or previously promoted
// deployments beyond the latest KeepProductionHistory ready ones per project,
// plus failed production builds older than cleanupGrace. Active aliases and
// rolled_back_from are always protected.
const disposableProduction = `(target='production' OR keep_history=1)
	AND NOT EXISTS(SELECT 1 FROM aliases WHERE deployment_id=deployments.id)
	AND NOT EXISTS(SELECT 1 FROM projects WHERE rolled_back_from=deployments.id)
	AND ((status='ready' AND id NOT IN (
		SELECT r.id FROM deployments r
		WHERE r.project=deployments.project AND (r.target='production' OR r.keep_history=1) AND r.status='ready'
		ORDER BY r.created_at DESC, r.id DESC
		LIMIT ?
	)) OR (status='failed' AND created_at<?))`

func (s *Store) CleanupCount(ctx context.Context) (int, error) {
	cutoff := time.Now().Add(-cleanupGrace).UnixMilli()
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM deployments WHERE `+disposablePreview+`)+(SELECT count(*) FROM cleanup_files)`, cutoff, cutoff).Scan(&n)
	return n, err
}

func (s *Store) QueuePreviewCleanup(ctx context.Context) error {
	cutoff := time.Now().Add(-cleanupGrace).UnixMilli()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO cleanup_files(id) SELECT id FROM deployments WHERE `+disposablePreview, cutoff, cutoff); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM deployments WHERE id IN (SELECT id FROM cleanup_files)`); err != nil {
		return err
	}
	return tx.Commit()
}

// OldDeploymentCount reports how many superseded production deployments (beyond
// KeepProductionHistory per project) and old failed production builds can be
// removed to free Docker images and disk space.
func (s *Store) OldDeploymentCount(ctx context.Context) (int, error) {
	cutoff := time.Now().Add(-cleanupGrace).UnixMilli()
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM deployments WHERE `+disposableProduction, KeepProductionHistory, cutoff).Scan(&n)
	return n, err
}

// QueueDeploymentCleanup queues superseded production deployments (keeping the
// live alias, rolled_back_from, and the newest KeepProductionHistory ready
// deployments per project) for container, image, and file removal.
func (s *Store) QueueDeploymentCleanup(ctx context.Context) error {
	cutoff := time.Now().Add(-cleanupGrace).UnixMilli()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO cleanup_files(id) SELECT id FROM deployments WHERE `+disposableProduction, KeepProductionHistory, cutoff); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM deployments WHERE id IN (SELECT id FROM cleanup_files)`); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) CleanupFiles(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id FROM cleanup_files")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
func (s *Store) FinishCleanup(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM cleanup_files WHERE id=?", id)
	return err
}

// IDTaken says whether a deployment ID is in use: by a deployment, or by a
// removed one whose files are still waiting to be deleted. The database
// refuses a new deployment with such an ID, so a build must not pick one.
func (s *Store) IDTaken(ctx context.Context, id string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM deployments WHERE id=?)+(SELECT count(*) FROM cleanup_files WHERE id=?)`, id, id).Scan(&n)
	return n > 0, err
}

func (s *Store) SaveAddresses(ctx context.Context, address, base string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for k, v := range map[string]string{SettingAddress: address, SettingBaseDomain: base} {
		if _, err = tx.ExecContext(ctx, `INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// AlignAliases moves generated production and branch addresses at startup,
// before accepting builds. Deployment IDs and custom domains stay valid.
func (s *Store) AlignAliases(ctx context.Context, base string) error {
	projects, err := s.AllProjects(ctx)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, p := range projects {
		if err := alignAliases(ctx, tx, p, base); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ChangePassword changes someone's password, if it's still the one they
// confirmed, and signs them out everywhere.
func (s *Store) ChangePassword(ctx context.Context, id int64, previous, hash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE users SET password_hash=?,failed_logins=0,locked_until=0 WHERE id=? AND password_hash=?", hash, id, previous)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("account changed during password update")
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=?", id); err != nil {
		return err
	}
	return tx.Commit()
}
