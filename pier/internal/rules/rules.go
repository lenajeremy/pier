// Package rules checks a project's alert rules. Every minute each rule runs
// its PromQL or LogQL query over its last few minutes; a value across its
// line for long enough fires an alert through the channels on the Alerts
// page, once, and once more when the value is back.
package rules

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"strings"
	"sync"
	"time"

	"pier/internal/alerts"
	"pier/internal/store"
	"pier/internal/telemetry"
)

// Step is how often a rule is checked, and the time between its points.
const Step = time.Minute

// KeepIncidents is how long an incident that ended stays in a rule's list.
const KeepIncidents = 90 * 24 * time.Hour

// Ops: which side of its line a rule's value mustn't be.
const (
	Over  = "over"
	Under = "under"
)

// Watcher checks every rule that isn't paused, each minute.
type Watcher struct {
	Store     *store.Store
	Telemetry *telemetry.Manager
	Alerts    *alerts.Notifier
	Log       *slog.Logger
	Now       func() time.Time // nil is time.Now; tests set it

	mu sync.Mutex // one rule's state changes at a time
}

func (w *Watcher) now() time.Time {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now()
}

// Point is a rule's value at one moment: the worst of its query's series,
// or nil when none had a value.
type Point struct {
	At int64 // ms since the epoch
	V  *float64
}

// MarshalJSON writes a point as [ms, value], as charts read series.
func (p Point) MarshalJSON() ([]byte, error) { return json.Marshal([2]any{p.At, p.V}) }

// Crossed reports whether v is on the wrong side of the line.
func Crossed(op string, v, line float64) bool {
	if op == Under {
		return v < line
	}
	return v > line
}

// worse reports whether a is further across the line than b.
func worse(op string, a, b float64) bool {
	if op == Under {
		return a < b
	}
	return a > b
}

// Fill puts the rule's environment into its query, where it says
// $environment: a dashboard's log queries name it in their selector.
func Fill(query, env string) string {
	v := env
	if v == "" {
		v = ".+"
	}
	return strings.ReplaceAll(query, "$environment", v)
}

// Values runs a rule's query from one minute to another, a point a minute,
// and keeps the worst series at each: the highest for a rule that watches
// for a value over its line, the lowest for one under it. It reports how
// many series the query returned.
func (w *Watcher) Values(ctx context.Context, r store.Rule, from, to time.Time) ([]Point, int, error) {
	if w.Telemetry == nil {
		return nil, 0, telemetry.ErrOff
	}
	from, to = from.Truncate(Step), to.Truncate(Step)
	if !to.After(from) {
		from = to.Add(-Step)
	}
	q := Fill(r.Query, r.Env)
	var res telemetry.Result
	var err error
	if r.Source == "logs" {
		res, err = w.Telemetry.LogMetric(ctx, r.Project, q, from, to, Step)
	} else {
		res, err = w.Telemetry.Query(ctx, r.Project, r.Env, q, from, to, Step)
	}
	if err != nil {
		return nil, 0, err
	}
	return worst(res.Series, r.Op, from, to), len(res.Series), nil
}

func worst(series []telemetry.Series, op string, from, to time.Time) []Point {
	at := map[int64]float64{}
	for _, s := range series {
		for _, p := range s.Values {
			if p[0] == nil || p[1] == nil || math.IsNaN(*p[1]) || math.IsInf(*p[1], 0) {
				continue
			}
			t, v := int64(math.Round(*p[0])), *p[1]
			if old, ok := at[t]; !ok || worse(op, v, old) {
				at[t] = v
			}
		}
	}
	var out []Point
	for t := from; !t.After(to); t = t.Add(Step) {
		p := Point{At: t.UnixMilli()}
		if v, ok := at[p.At]; ok {
			p.V = &v
		}
		out = append(out, p)
	}
	return out
}

// Episode is one stretch of a rule's value across its line: when it
// crossed, when it would fire, having stayed across for long enough, and
// when it came back. A zero FiredAt never fired; a zero EndedAt is still
// across at the last point.
type Episode struct {
	OverAt  int64   `json:"over_at"`
	FiredAt int64   `json:"fired_at,omitempty"`
	EndedAt int64   `json:"ended_at,omitempty"`
	Peak    float64 `json:"peak"`
}

// Episodes finds every stretch across the line in a run of points. A point
// with no value ends a stretch, as a check with no data would.
func Episodes(points []Point, op string, line float64, wait time.Duration) []Episode {
	out := []Episode{}
	var cur *Episode
	for _, p := range points {
		if p.V != nil && Crossed(op, *p.V, line) {
			if cur == nil {
				cur = &Episode{OverAt: p.At, Peak: *p.V}
			} else if worse(op, *p.V, cur.Peak) {
				cur.Peak = *p.V
			}
			if cur.FiredAt == 0 && p.At-cur.OverAt >= wait.Milliseconds() {
				cur.FiredAt = p.At
			}
			continue
		}
		if cur != nil {
			cur.EndedAt = p.At
			out = append(out, *cur)
			cur = nil
		}
	}
	if cur != nil {
		out = append(out, *cur)
	}
	return out
}

// Judge says what a check's points mean for a rule: its state, when the
// value crossed (while it's across), and the last value. The points end at
// the check's own minute.
func Judge(points []Point, r store.Rule) (state string, over time.Time, value *float64) {
	if len(points) == 0 || points[len(points)-1].V == nil {
		return store.RuleNoData, time.Time{}, nil
	}
	last := points[len(points)-1]
	value = last.V
	if !Crossed(r.Op, *last.V, r.Threshold) {
		return store.RuleOK, time.Time{}, value
	}
	start := len(points) - 1
	for start > 0 && points[start-1].V != nil && Crossed(r.Op, *points[start-1].V, r.Threshold) {
		start--
	}
	over = time.UnixMilli(points[start].At)
	// Across for the whole window: it may have crossed before it began.
	if start == 0 && (r.State == store.RulePending || r.State == store.RuleFiring) && !r.OverSince.IsZero() && r.OverSince.Before(over) {
		over = r.OverSince
	}
	if time.UnixMilli(last.At).Sub(over) >= time.Duration(r.For)*time.Second {
		return store.RuleFiring, over, value
	}
	return store.RulePending, over, value
}

// Run checks every rule each minute, a few seconds into it so the minute's
// points are in, until ctx ends. Nothing is checked while telemetry is off;
// each rule keeps the state it had.
func (w *Watcher) Run(ctx context.Context) {
	var pruned time.Time
	for {
		now := w.now()
		next := now.Truncate(Step).Add(Step + 5*time.Second)
		select {
		case <-ctx.Done():
			return
		case <-time.After(next.Sub(now)):
		}
		w.CheckAll(ctx)
		if time.Since(pruned) > time.Hour {
			pruned = time.Now()
			if _, err := w.Store.PruneRuleIncidents(ctx, time.Now().Add(-KeepIncidents)); err != nil {
				w.Log.Warn("clear old alert rule incidents", "err", err)
			}
		}
	}
}

// CheckAll checks every rule that isn't paused, four at a time.
func (w *Watcher) CheckAll(ctx context.Context) {
	if w.Telemetry == nil || !w.Telemetry.On(ctx) {
		return
	}
	list, err := w.Store.ActiveRules(ctx)
	if err != nil {
		w.Log.Warn("read alert rules", "err", err)
		return
	}
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, r := range list {
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-sem; wg.Done() }()
			w.Check(ctx, r)
		}()
	}
	wg.Wait()
}

// Check runs one rule's query now, records what it found, and sends an
// alert when the rule fires or comes back.
func (w *Watcher) Check(ctx context.Context, r store.Rule) store.Rule {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	now := w.now()
	end := now.Truncate(Step)
	points, _, err := w.Values(ctx, r, end.Add(-time.Duration(r.For)*time.Second-Step), end)
	w.mu.Lock()
	defer w.mu.Unlock()
	bg := context.WithoutCancel(ctx)
	cur, rerr := w.Store.RuleByID(bg, r.Project, r.ID)
	// Paused, deleted or changed while its query ran: the next check sees it
	// as it is now.
	if rerr != nil || !cur.Paused.IsZero() || !cur.UpdatedAt.Equal(r.UpdatedAt) {
		return cur
	}
	next := cur
	next.CheckedAt = now
	next.Error = ""
	if err != nil {
		next.State, next.OverSince, next.Value = store.RuleError, time.Time{}, nil
		next.Error = problem(err)
	} else {
		next.State, next.OverSince, next.Value = Judge(points, cur)
	}
	switch {
	case cur.State == store.RuleFiring && next.State != store.RuleOK:
		// Firing until the value is back: a gap in the data or a check
		// that failed doesn't fix anything.
		next.State, next.Since = store.RuleFiring, cur.Since
		if next.OverSince.IsZero() {
			next.OverSince = cur.OverSince
		}
		if next.Value != nil {
			w.raisePeak(bg, cur, *next.Value)
		}
	case next.State == store.RuleFiring:
		fired := next.OverSince.Add(time.Duration(cur.For) * time.Second)
		if fired.After(end) {
			fired = end
		}
		next.Since = fired
		w.fire(bg, next, fired, peakOf(points, next))
	case cur.State == store.RuleFiring && next.State == store.RuleOK:
		next.Since = end
		w.recover(bg, next, end)
	case next.State == store.RulePending:
		next.Since = next.OverSince
	case next.State != cur.State:
		next.Since = now
	}
	if err := w.Store.SetRuleState(bg, next); err != nil {
		w.Log.Warn("record an alert rule's check", "rule", cur.ID, "err", err)
	}
	return next
}

// problem is why a check couldn't run, in a sentence for the dashboard.
func problem(err error) string {
	var qe telemetry.QueryError
	if errors.As(err, &qe) {
		return qe.Msg
	}
	if errors.Is(err, telemetry.ErrOff) {
		return "Traces, metrics and logs are off."
	}
	return err.Error()
}

// peakOf is the worst value since the rule's value crossed.
func peakOf(points []Point, r store.Rule) float64 {
	peak := 0.0
	seen := false
	for _, p := range points {
		if p.V == nil || p.At < r.OverSince.UnixMilli() {
			continue
		}
		if !seen || worse(r.Op, *p.V, peak) {
			peak, seen = *p.V, true
		}
	}
	return peak
}

func (w *Watcher) raisePeak(ctx context.Context, r store.Rule, v float64) {
	inc, ok, err := w.Store.OpenIncidentOf(ctx, r.ID)
	if err != nil || !ok || !worse(r.Op, v, inc.Peak) {
		return
	}
	if err := w.Store.RaiseIncidentPeak(ctx, inc.ID, v); err != nil {
		w.Log.Warn("record an alert rule's peak", "rule", r.ID, "err", err)
	}
}

// sentTo names the channels a rule's alert goes through now, as people
// know them: email, slack, discord, webhook.
func (w *Watcher) sentTo(ctx context.Context, r store.Rule) []string {
	out := []string{}
	if w.Alerts == nil || len(r.Channels) == 0 {
		return out
	}
	set, err := w.Alerts.Channels(ctx)
	if err != nil {
		return out
	}
	for _, kind := range alerts.Kinds {
		c, ok := set[kind]
		if !ok || !contains(r.Channels, kind) {
			continue
		}
		name := kind
		if kind == alerts.Chat && c.Chat != nil && c.Chat.Service != "" {
			name = c.Chat.Service
		}
		out = append(out, name)
	}
	return out
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func (w *Watcher) fire(ctx context.Context, r store.Rule, at time.Time, peak float64) {
	if _, ok, _ := w.Store.OpenIncidentOf(ctx, r.ID); ok {
		return
	}
	sent := w.sentTo(ctx, r)
	if _, err := w.Store.OpenRuleIncident(ctx, store.RuleIncident{Rule: r.ID, OverAt: r.OverSince, FiredAt: at, Peak: peak, Value: r.Value, SentTo: sent}); err != nil {
		w.Log.Warn("record an alert rule's incident", "rule", r.ID, "err", err)
		return
	}
	w.Log.Info("alert rule fired", "project", r.Project, "rule", r.Name)
	if w.Alerts != nil && len(r.Channels) > 0 {
		w.Alerts.Raise(ctx, Fired(w.named(ctx, r), r.Value, at))
	}
}

func (w *Watcher) recover(ctx context.Context, r store.Rule, at time.Time) {
	inc, ok, err := w.Store.OpenIncidentOf(ctx, r.ID)
	if err != nil || !ok {
		return
	}
	if err := w.Store.EndRuleIncident(ctx, inc.ID, at); err != nil {
		w.Log.Warn("record an alert rule's incident", "rule", r.ID, "err", err)
	}
	w.Log.Info("alert rule is back", "project", r.Project, "rule", r.Name)
	if w.Alerts != nil && len(r.Channels) > 0 {
		w.Alerts.Resolve(ctx, Fixed(w.named(ctx, r), inc, at))
	}
}

// named is a rule with what its project is called now in place of the key
// it's filed under, for the words of an alert.
func (w *Watcher) named(ctx context.Context, r store.Rule) store.Rule {
	r.Project = w.Store.ProjectName(ctx, r.Project)
	return r
}
