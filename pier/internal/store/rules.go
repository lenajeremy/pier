package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Rule is an alert rule: a query on a project's metrics or logs, a line
// its value mustn't cross for so long, and where the alert goes. The last
// check's state is kept with it, so pierd starting again carries on.
type Rule struct {
	ID        int64     `json:"id"`
	Project   string    `json:"-"`
	Name      string    `json:"name"`
	Source    string    `json:"source"`          // metrics or logs
	Query     string    `json:"query"`           // PromQL or LogQL
	Built     string    `json:"built,omitempty"` // the dashboard's builder settings, JSON, kept as they came
	What      string    `json:"what"`            // what the value is, in words: "p95 response time of `POST /api/checkout`"
	Unit      string    `json:"unit"`            // how to read the value: seconds, bytes, ratio and so on
	Op        string    `json:"op"`              // over or under
	Threshold float64   `json:"threshold"`
	For       int       `json:"for"`      // seconds the value stays across before it fires
	Env       string    `json:"env"`      // production, preview, or empty for both
	Channels  []string  `json:"channels"` // email, chat, webhook
	Paused    time.Time `json:"-"`
	CreatedAt time.Time `json:"created_at"`
	CreatedBy string    `json:"created_by,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`

	State     string    `json:"state"` // empty until checked, then ok, pending, firing, nodata or error
	Since     time.Time `json:"-"`     // when it came to State
	OverSince time.Time `json:"-"`     // when the value crossed, while pending or firing
	Value     *float64  `json:"value"` // the last value seen
	CheckedAt time.Time `json:"-"`
	Error     string    `json:"error,omitempty"` // why the last check couldn't run
}

// Rule states.
const (
	RuleOK      = "ok"
	RulePending = "pending"
	RuleFiring  = "firing"
	RuleNoData  = "nodata"
	RuleError   = "error"
)

// RuleIncident is one time a rule fired: from when the value crossed,
// through when it fired, to when it came back.
type RuleIncident struct {
	ID      int64     `json:"id"`
	Rule    int64     `json:"-"`
	OverAt  time.Time `json:"over_at"`
	FiredAt time.Time `json:"fired_at"`
	EndedAt time.Time `json:"-"`
	Peak    float64   `json:"peak"`
	Value   *float64  `json:"-"`       // what the alert said the value was
	SentTo  []string  `json:"sent_to"` // email, slack, discord, webhook, as they were then
}

// ErrNoRule means the project has no alert rule by that ID.
var ErrNoRule = errors.New("there's no alert rule by that ID")

// ErrRuleName means the project already has a rule by that name.
var ErrRuleName = errors.New("there's already an alert rule by that name")

const ruleCols = `id, project, name, source, query, built, what, unit, op, threshold, for_s, env, channels, paused_at,
	created_at, created_by, updated_at, state, state_since, over_since, value, checked_at, error`

func scanRule(row interface{ Scan(...any) error }) (Rule, error) {
	var r Rule
	var channels string
	var paused, created, updated, since, over, checked int64
	var value sql.NullFloat64
	err := row.Scan(&r.ID, &r.Project, &r.Name, &r.Source, &r.Query, &r.Built, &r.What, &r.Unit, &r.Op, &r.Threshold, &r.For, &r.Env, &channels, &paused,
		&created, &r.CreatedBy, &updated, &r.State, &since, &over, &value, &checked, &r.Error)
	r.Channels = splitList(channels)
	r.Paused, r.CreatedAt, r.UpdatedAt = fromMS(paused), fromMS(created), fromMS(updated)
	r.Since, r.OverSince, r.CheckedAt = fromMS(since), fromMS(over), fromMS(checked)
	if value.Valid {
		v := value.Float64
		r.Value = &v
	}
	return r, err
}

func splitList(s string) []string {
	out := []string{}
	for _, v := range strings.Split(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func (s *Store) rules(ctx context.Context, where string, args ...any) ([]Rule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+ruleCols+` FROM alert_rules `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Rule{}
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Rules lists a project's alert rules by name.
func (s *Store) Rules(ctx context.Context, project string) ([]Rule, error) {
	return s.rules(ctx, `WHERE project = ? ORDER BY name COLLATE NOCASE`, project)
}

// ActiveRules lists every project's rules that aren't paused.
func (s *Store) ActiveRules(ctx context.Context) ([]Rule, error) {
	return s.rules(ctx, `WHERE paused_at = 0 ORDER BY id`)
}

// RuleByID reads one of a project's rules.
func (s *Store) RuleByID(ctx context.Context, project string, id int64) (Rule, error) {
	r, err := scanRule(s.db.QueryRowContext(ctx, `SELECT `+ruleCols+` FROM alert_rules WHERE project = ? AND id = ?`, project, id))
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNoRule
	}
	return r, err
}

// SaveRule creates a rule when r.ID is 0, or changes one's settings. Its
// state is the checker's and stays as it was.
func (s *Store) SaveRule(ctx context.Context, r Rule) (Rule, error) {
	now := time.Now()
	r.UpdatedAt = now
	channels := strings.Join(r.Channels, ",")
	var err error
	if r.ID == 0 {
		r.CreatedAt = now
		var res sql.Result
		res, err = s.db.ExecContext(ctx, `INSERT INTO alert_rules(project, name, source, query, built, what, unit, op, threshold, for_s, env, channels, created_at, created_by, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			r.Project, r.Name, r.Source, r.Query, r.Built, r.What, r.Unit, r.Op, r.Threshold, r.For, r.Env, channels, now.UnixMilli(), r.CreatedBy, now.UnixMilli())
		if err == nil {
			r.ID, err = res.LastInsertId()
		}
	} else {
		var res sql.Result
		res, err = s.db.ExecContext(ctx, `UPDATE alert_rules SET name = ?, source = ?, query = ?, built = ?, what = ?, unit = ?, op = ?, threshold = ?, for_s = ?, env = ?, channels = ?, updated_at = ?
			WHERE project = ? AND id = ?`,
			r.Name, r.Source, r.Query, r.Built, r.What, r.Unit, r.Op, r.Threshold, r.For, r.Env, channels, now.UnixMilli(), r.Project, r.ID)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				return Rule{}, ErrNoRule
			}
		}
	}
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return Rule{}, ErrRuleName
	}
	if err != nil {
		return Rule{}, err
	}
	return s.RuleByID(ctx, r.Project, r.ID)
}

// DeleteRule removes a rule, its incidents, and the open alert about it,
// so no recovery is sent for a rule that's gone.
func (s *Store) DeleteRule(ctx context.Context, project string, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM alert_rules WHERE project = ? AND id = ?`, project, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoRule
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM alert_rule_incidents WHERE rule = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM alert_incidents WHERE key = ?`, RuleKey(id)); err != nil {
		return err
	}
	return tx.Commit()
}

// RuleKey is the alert incident a rule's alerts belong to.
func RuleKey(id int64) string { return "rule:" + strconv.FormatInt(id, 10) }

// PauseRule stops or starts a rule's checks. Pausing one that's firing
// ends its incident without a recovery alert: nobody fixed it, it's only
// no longer watched. Resuming starts again from nothing.
func (s *Store) PauseRule(ctx context.Context, project string, id int64, pause bool) (Rule, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Rule{}, err
	}
	defer tx.Rollback()
	now := time.Now().UnixMilli()
	var res sql.Result
	if pause {
		res, err = tx.ExecContext(ctx, `UPDATE alert_rules SET paused_at = ?, state = '', state_since = ?, over_since = 0, error = '' WHERE project = ? AND id = ? AND paused_at = 0`, now, now, project, id)
	} else {
		res, err = tx.ExecContext(ctx, `UPDATE alert_rules SET paused_at = 0, state = '', state_since = ?, over_since = 0, error = '' WHERE project = ? AND id = ? AND paused_at != 0`, now, project, id)
	}
	if err != nil {
		return Rule{}, err
	}
	if n, _ := res.RowsAffected(); n > 0 && pause {
		if _, err := tx.ExecContext(ctx, `UPDATE alert_rule_incidents SET ended_at = ? WHERE rule = ? AND ended_at = 0`, now, id); err != nil {
			return Rule{}, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM alert_incidents WHERE key = ?`, RuleKey(id)); err != nil {
			return Rule{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Rule{}, err
	}
	return s.RuleByID(ctx, project, id)
}

// SetRuleState records what a check found. A rule paused or deleted while
// it was being checked is left as it is.
func (s *Store) SetRuleState(ctx context.Context, r Rule) error {
	var value any
	if r.Value != nil {
		value = *r.Value
	}
	_, err := s.db.ExecContext(ctx, `UPDATE alert_rules SET state = ?, state_since = ?, over_since = ?, value = ?, checked_at = ?, error = ? WHERE id = ? AND paused_at = 0`,
		r.State, ms(r.Since), ms(r.OverSince), value, ms(r.CheckedAt), r.Error, r.ID)
	return err
}

const incidentCols = `id, rule, over_at, fired_at, ended_at, peak, value, sent_to`

func scanIncident(row interface{ Scan(...any) error }) (RuleIncident, error) {
	var i RuleIncident
	var over, fired, ended int64
	var sent string
	err := row.Scan(&i.ID, &i.Rule, &over, &fired, &ended, &i.Peak, &i.Value, &sent)
	i.OverAt, i.FiredAt, i.EndedAt = fromMS(over), fromMS(fired), fromMS(ended)
	i.SentTo = splitList(sent)
	return i, err
}

// OpenRuleIncident records that a rule fired.
func (s *Store) OpenRuleIncident(ctx context.Context, i RuleIncident) (RuleIncident, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO alert_rule_incidents(rule, over_at, fired_at, peak, value, sent_to) VALUES(?, ?, ?, ?, ?, ?)`,
		i.Rule, ms(i.OverAt), ms(i.FiredAt), i.Peak, i.Value, strings.Join(i.SentTo, ","))
	if err != nil {
		return i, err
	}
	i.ID, err = res.LastInsertId()
	return i, err
}

// OpenIncidentOf reads a rule's incident that hasn't ended, if it has one.
func (s *Store) OpenIncidentOf(ctx context.Context, rule int64) (RuleIncident, bool, error) {
	i, err := scanIncident(s.db.QueryRowContext(ctx, `SELECT `+incidentCols+` FROM alert_rule_incidents WHERE rule = ? AND ended_at = 0 ORDER BY id DESC LIMIT 1`, rule))
	if errors.Is(err, sql.ErrNoRows) {
		return i, false, nil
	}
	return i, err == nil, err
}

// RaiseIncidentPeak keeps the highest (or, for a rule that watches for a
// value under its line, the lowest) value an incident reached.
func (s *Store) RaiseIncidentPeak(ctx context.Context, id int64, peak float64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE alert_rule_incidents SET peak = ? WHERE id = ?`, peak, id)
	return err
}

// EndRuleIncident records when an incident's value came back.
func (s *Store) EndRuleIncident(ctx context.Context, id int64, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE alert_rule_incidents SET ended_at = ? WHERE id = ? AND ended_at = 0`, ms(at), id)
	return err
}

// RuleIncidents lists a rule's incidents that were open at any time since
// a moment, newest first.
func (s *Store) RuleIncidents(ctx context.Context, rule int64, since time.Time, limit int) ([]RuleIncident, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+incidentCols+` FROM alert_rule_incidents WHERE rule = ? AND (ended_at = 0 OR ended_at >= ?)
		ORDER BY fired_at DESC, id DESC LIMIT ?`, rule, ms(since), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RuleIncident{}
	for rows.Next() {
		i, err := scanIncident(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// PruneRuleIncidents clears incidents that ended before a moment.
func (s *Store) PruneRuleIncidents(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM alert_rule_incidents WHERE ended_at != 0 AND ended_at < ?`, ms(before))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
