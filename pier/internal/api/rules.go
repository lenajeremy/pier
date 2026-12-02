package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"pier/internal/alerts"
	"pier/internal/rules"
	"pier/internal/store"
	"pier/internal/telemetry"
)

// A project's alert rules, in Analytics: a query on its metrics or logs, a
// line its value mustn't cross for so long, and the channels the alert
// goes to. rules.Watcher checks them; these routes list, change and chart
// them.

// MaxRules is how many alert rules a project can have.
const MaxRules = 100

var ruleUnits = []string{"", "per second", "seconds", "milliseconds", "microseconds", "nanoseconds", "bytes", "ratio", "percent"}

type ruleBody struct {
	Name      string          `json:"name"`
	Source    string          `json:"source"`
	Query     string          `json:"query"`
	Built     json.RawMessage `json:"built"`
	What      string          `json:"what"`
	Unit      string          `json:"unit"`
	Op        string          `json:"op"`
	Threshold float64         `json:"threshold"`
	For       int             `json:"for"`
	Env       string          `json:"env"`
	Channels  []string        `json:"channels"`
}

// check reads a rule's settings, or says what's wrong with them.
func (b *ruleBody) check(named bool) string {
	b.Name, b.Query, b.What = strings.TrimSpace(b.Name), strings.TrimSpace(b.Query), strings.TrimSpace(b.What)
	switch {
	case named && (b.Name == "" || len([]rune(b.Name)) > 80):
		return "a rule's name is 1 to 80 characters"
	case b.Source != "metrics" && b.Source != "logs":
		return "a rule's query is on metrics or logs"
	case b.Query == "" || len(b.Query) > 8192:
		return "write the rule's query"
	case len([]rune(b.What)) > 200:
		return "say what the value is in up to 200 characters"
	case !slices.Contains(ruleUnits, b.Unit):
		return "that isn't a unit a rule knows"
	case b.Op != rules.Over && b.Op != rules.Under:
		return "a rule watches for a value over or under its line"
	case math.IsNaN(b.Threshold) || math.IsInf(b.Threshold, 0):
		return "the line is a number"
	case b.For < 0 || b.For > 86400 || b.For%60 != 0:
		return "a rule waits whole minutes, up to a day"
	case b.Env != "" && b.Env != "production" && b.Env != "preview":
		return "a rule runs on production, previews or both"
	case len(b.Built) > 16<<10:
		return "the builder's settings are too long"
	}
	if len(b.Built) > 0 && !json.Valid(b.Built) {
		return "the builder's settings aren't JSON"
	}
	seen := []string{}
	for _, c := range b.Channels {
		if !slices.Contains(alerts.Kinds, c) {
			return "a rule sends by email, chat or webhook"
		}
		if !slices.Contains(seen, c) {
			seen = append(seen, c)
		}
	}
	b.Channels = seen
	return ""
}

func (b ruleBody) rule(project string) store.Rule {
	built := ""
	if len(b.Built) > 0 && string(b.Built) != "null" {
		built = string(b.Built)
	}
	return store.Rule{Project: project, Name: b.Name, Source: b.Source, Query: b.Query, Built: built, What: b.What, Unit: b.Unit,
		Op: b.Op, Threshold: b.Threshold, For: b.For, Env: b.Env, Channels: b.Channels}
}

func readRule(w http.ResponseWriter, r *http.Request, named bool) (ruleBody, bool) {
	var b ruleBody
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&b); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "send the rule as JSON"})
		return b, false
	}
	if msg := b.check(named); msg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return b, false
	}
	return b, true
}

func msOf(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UnixMilli()
}

func ruleJSON(r store.Rule) map[string]any {
	var built any
	if r.Built != "" {
		built = json.RawMessage(r.Built)
	}
	state := r.State
	if !r.Paused.IsZero() {
		state = "paused"
	}
	return map[string]any{
		"id": r.ID, "name": r.Name, "source": r.Source, "query": r.Query, "built": built, "what": r.What, "unit": r.Unit,
		"op": r.Op, "threshold": r.Threshold, "for": r.For, "env": r.Env, "channels": r.Channels,
		"paused_at": msOf(r.Paused), "created_at": r.CreatedAt.UnixMilli(), "created_by": r.CreatedBy, "updated_at": r.UpdatedAt.UnixMilli(),
		"state": state, "since": msOf(r.Since), "over_since": msOf(r.OverSince), "value": r.Value, "checked_at": msOf(r.CheckedAt), "error": r.Error,
	}
}

func incidentJSON(i store.RuleIncident) map[string]any {
	return map[string]any{"id": i.ID, "over_at": i.OverAt.UnixMilli(), "fired_at": i.FiredAt.UnixMilli(), "ended_at": msOf(i.EndedAt), "peak": i.Peak, "sent_to": i.SentTo}
}

// ruleChannel is an alert channel as a rule's form shows it: whether it's
// set up and what it does, never its settings.
type ruleChannel struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Set  bool   `json:"set"`
	Note string `json:"note"`
}

func (a *API) ruleChannels(ctx context.Context) []ruleChannel {
	set := map[string]alerts.Configured{}
	if a.Alerts != nil {
		if c, err := a.Alerts.Channels(ctx); err == nil {
			set = c
		}
	}
	out := []ruleChannel{}
	for _, kind := range alerts.Kinds {
		c, ok := set[kind]
		ch := ruleChannel{Kind: kind, Set: ok, Note: "Not set up yet"}
		switch kind {
		case alerts.Email:
			ch.Name = "Email"
			if ok {
				people, _ := a.Store.AlertRecipients(ctx)
				switch len(people) {
				case 0:
					ch.Note = "Everyone has alert emails off"
				case 1:
					ch.Note = "To the 1 person with alert emails on"
				default:
					ch.Note = fmt.Sprintf("To the %d people with alert emails on", len(people))
				}
			}
		case alerts.Chat:
			ch.Name = "Slack or Discord"
			if ok && c.Chat != nil {
				ch.Name = map[string]string{alerts.Slack: "Slack", alerts.Discord: "Discord"}[c.Chat.Service]
				ch.Note = "Posts in the channel it was set up for"
				if c.Chat.Channel != "" {
					ch.Note = "Posts in " + c.Chat.Channel
				}
			}
		case alerts.Webhook:
			ch.Name = "Webhook"
			if ok {
				ch.Note = "Signed JSON to your endpoint"
			}
		}
		out = append(out, ch)
	}
	return out
}

func (a *API) ruleFail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNoRule):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, store.ErrRuleName):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		a.fail(w, err)
	}
}

func ruleID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": store.ErrNoRule.Error()})
		return 0, false
	}
	return id, true
}

func (a *API) telemetryOn(ctx context.Context) bool {
	return a.Telemetry != nil && a.Telemetry.On(ctx)
}

// projectRules is GET /api/projects/{project}/alert-rules: the rules, each
// with the state its last check found, and the channels a rule can use.
func (a *API) projectRules(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("project")
	if _, ok := a.findProject(w, r, name); !ok {
		return
	}
	list, err := a.Store.Rules(r.Context(), name)
	if err != nil {
		a.fail(w, err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, rule := range list {
		out = append(out, ruleJSON(rule))
	}
	writeJSON(w, http.StatusOK, map[string]any{"on": a.telemetryOn(r.Context()), "rules": out, "channels": a.ruleChannels(r.Context())})
}

// projectRule is GET /api/projects/{project}/alert-rules/{id}: the rule,
// its incidents in the last 7 days, and the words its alerts send.
func (a *API) projectRule(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("project")
	if _, ok := a.findProject(w, r, name); !ok {
		return
	}
	id, ok := ruleID(w, r)
	if !ok {
		return
	}
	rule, err := a.Store.RuleByID(r.Context(), name, id)
	if err != nil {
		a.ruleFail(w, err)
		return
	}
	list, err := a.Store.RuleIncidents(r.Context(), id, time.Now().Add(-7*24*time.Hour), 100)
	if err != nil {
		a.fail(w, err)
		return
	}
	incidents := make([]map[string]any, 0, len(list))
	for _, i := range list {
		incidents = append(incidents, incidentJSON(i))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"on": a.telemetryOn(r.Context()), "rule": ruleJSON(rule), "incidents": incidents,
		"messages": ruleMessages(rule, list), "channels": a.ruleChannels(r.Context()),
	})
}

type ruleMessage struct {
	Title   string      `json:"title"`
	Summary string      `json:"summary"`
	Facts   [][2]string `json:"facts"`
	At      int64       `json:"at,omitempty"`
	Fixed   bool        `json:"fixed,omitempty"`
}

// ruleMessages are the words a rule's alerts say, from its latest incident
// when it has one: what fired, and what came back.
func ruleMessages(rule store.Rule, list []store.RuleIncident) []ruleMessage {
	msg := func(e alerts.Event, fixed bool, at time.Time) ruleMessage {
		m := ruleMessage{Title: e.Title, Summary: e.Summary, Facts: alerts.Facts(e), Fixed: fixed}
		if m.Facts == nil {
			m.Facts = [][2]string{}
		}
		if !at.IsZero() {
			m.At = at.UnixMilli()
		}
		return m
	}
	if len(list) == 0 {
		fired := rules.Fired(rule, nil, time.Time{})
		back := "under"
		if rule.Op == rules.Under {
			back = "over"
		}
		fixed := rules.Fixed(rule, store.RuleIncident{}, time.Now())
		worst := "the peak"
		if rule.Op == rules.Under {
			worst = "the lowest value"
		}
		fixed.Summary = "Back " + back + " " + rules.Format(rule.Threshold, rule.Unit) + ", with how long it lasted and " + worst + "."
		return []ruleMessage{msg(fired, false, time.Time{}), msg(fixed, true, time.Time{})}
	}
	// The newest that fired, and the newest that came back.
	out := []ruleMessage{}
	last := list[0]
	// The value the alert said; without one, the peak.
	value := last.Value
	if value == nil {
		peak := last.Peak
		value = &peak
	}
	out = append(out, msg(rules.Fired(rule, value, last.FiredAt), false, last.FiredAt))
	for _, i := range list {
		if !i.EndedAt.IsZero() {
			out = append(out, msg(rules.Fixed(rule, i, i.EndedAt), true, i.EndedAt))
			break
		}
	}
	return out
}

// ruleSpan is the ?from= and ?to= a chart asked for, up to a day, within
// what the telemetry stack keeps.
func ruleSpan(r *http.Request) (time.Time, time.Time) {
	from, to := traceSpan(r)
	if r.URL.Query().Get("from") == "" {
		from = to - (3 * time.Hour).Milliseconds()
	}
	if to-from > (24 * time.Hour).Milliseconds() {
		from = to - (24 * time.Hour).Milliseconds()
	}
	return time.UnixMilli(from), time.UnixMilli(to)
}

type band struct {
	From int64  `json:"from"`
	To   int64  `json:"to"`
	Kind string `json:"kind"` // pending or firing
	Open bool   `json:"open,omitempty"`
}

// ruleValues is GET /api/projects/{project}/alert-rules/{id}/values: the
// rule's value over a span, a point a minute, and when it was waiting to
// fire and firing, from its incidents.
func (a *API) ruleValues(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("project")
	if _, ok := a.findProject(w, r, name); !ok {
		return
	}
	id, ok := ruleID(w, r)
	if !ok {
		return
	}
	rule, err := a.Store.RuleByID(r.Context(), name, id)
	if err != nil {
		a.ruleFail(w, err)
		return
	}
	if !a.telemetryOn(r.Context()) || a.Rules == nil {
		a.telemetryFail(w, telemetry.ErrOff)
		return
	}
	from, to := ruleSpan(r)
	points, series, err := a.Rules.Values(r.Context(), rule, from, to)
	if err != nil {
		a.telemetryFail(w, err)
		return
	}
	list, err := a.Store.RuleIncidents(r.Context(), id, from, 100)
	if err != nil {
		a.fail(w, err)
		return
	}
	bands := []band{}
	for _, i := range list {
		if i.FiredAt.After(to) {
			continue
		}
		end, open := i.EndedAt, i.EndedAt.IsZero()
		if open {
			end = to
		}
		bands = append(bands, band{From: i.OverAt.UnixMilli(), To: i.FiredAt.UnixMilli(), Kind: "pending"}, band{From: i.FiredAt.UnixMilli(), To: end.UnixMilli(), Kind: "firing", Open: open})
	}
	if rule.State == store.RulePending && rule.Paused.IsZero() && !rule.OverSince.IsZero() {
		bands = append(bands, band{From: rule.OverSince.UnixMilli(), To: to.UnixMilli(), Kind: "pending", Open: true})
	}
	writeJSON(w, http.StatusOK, map[string]any{"points": points, "series": series, "bands": bands, "from": from.UnixMilli(), "to": to.UnixMilli()})
}

// previewRule is POST /api/projects/{project}/alert-rules/preview: a rule
// not saved yet, run over a span, and each time it would have fired.
func (a *API) previewRule(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("project")
	if _, ok := a.findProject(w, r, name); !ok {
		return
	}
	b, ok := readRule(w, r, false)
	if !ok {
		return
	}
	if !a.telemetryOn(r.Context()) || a.Rules == nil {
		a.telemetryFail(w, telemetry.ErrOff)
		return
	}
	from, to := ruleSpan(r)
	rule := b.rule(name)
	points, series, err := a.Rules.Values(r.Context(), rule, from, to)
	if err != nil {
		a.telemetryFail(w, err)
		return
	}
	episodes := rules.Episodes(points, rule.Op, rule.Threshold, time.Duration(rule.For)*time.Second)
	writeJSON(w, http.StatusOK, map[string]any{"points": points, "series": series, "episodes": episodes, "from": from.UnixMilli(), "to": to.UnixMilli()})
}

// tryRule runs a rule's query once, so a query Prometheus or Loki can't
// read is refused when it's saved, not found at its first check. When the
// stack is off or down it can't be tried, and that's no reason to refuse.
func (a *API) tryRule(w http.ResponseWriter, r *http.Request, rule store.Rule) bool {
	if !a.telemetryOn(r.Context()) || a.Rules == nil {
		return true
	}
	now := time.Now()
	_, _, err := a.Rules.Values(r.Context(), rule, now.Add(-5*time.Minute), now)
	var qe telemetry.QueryError
	if errors.As(err, &qe) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": qe.Msg})
		return false
	}
	return true
}

// checkNow checks a rule that was just made or changed, so its list shows
// where it stands at once.
func (a *API) checkNow(ctx context.Context, rule store.Rule) store.Rule {
	if !a.telemetryOn(ctx) || a.Rules == nil {
		return rule
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	return a.Rules.Check(ctx, rule)
}

func (a *API) createRule(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("project")
	if _, ok := a.findProject(w, r, name); !ok {
		return
	}
	b, ok := readRule(w, r, true)
	if !ok {
		return
	}
	list, err := a.Store.Rules(r.Context(), name)
	if err != nil {
		a.fail(w, err)
		return
	}
	if len(list) >= MaxRules {
		writeJSON(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("a project has up to %d alert rules", MaxRules)})
		return
	}
	rule := b.rule(name)
	rule.CreatedBy = userFrom(r.Context()).DisplayName()
	if !a.tryRule(w, r, rule) {
		return
	}
	rule, err = a.Store.SaveRule(r.Context(), rule)
	if err != nil {
		a.ruleFail(w, err)
		return
	}
	a.event(r.Context(), name, "Made the alert rule "+rule.Name, "", "")
	writeJSON(w, http.StatusCreated, ruleJSON(a.checkNow(r.Context(), rule)))
}

func (a *API) saveRule(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("project")
	if _, ok := a.findProject(w, r, name); !ok {
		return
	}
	id, ok := ruleID(w, r)
	if !ok {
		return
	}
	b, ok := readRule(w, r, true)
	if !ok {
		return
	}
	rule := b.rule(name)
	rule.ID = id
	if !a.tryRule(w, r, rule) {
		return
	}
	rule, err := a.Store.SaveRule(r.Context(), rule)
	if err != nil {
		a.ruleFail(w, err)
		return
	}
	a.event(r.Context(), name, "Changed the alert rule "+rule.Name, "", "")
	if rule.Paused.IsZero() {
		rule = a.checkNow(r.Context(), rule)
	}
	writeJSON(w, http.StatusOK, ruleJSON(rule))
}

// pauseRule is POST /api/projects/{project}/alert-rules/{id}/pause, and
// /resume: a paused rule isn't checked and sends nothing.
func (a *API) pauseRule(pause bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("project")
		if _, ok := a.findProject(w, r, name); !ok {
			return
		}
		id, ok := ruleID(w, r)
		if !ok {
			return
		}
		rule, err := a.Store.PauseRule(r.Context(), name, id, pause)
		if err != nil {
			a.ruleFail(w, err)
			return
		}
		if pause {
			a.event(r.Context(), name, "Paused the alert rule "+rule.Name, "", "")
		} else {
			a.event(r.Context(), name, "Resumed the alert rule "+rule.Name, "", "")
			rule = a.checkNow(r.Context(), rule)
		}
		writeJSON(w, http.StatusOK, ruleJSON(rule))
	}
}

func (a *API) deleteRule(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("project")
	if _, ok := a.findProject(w, r, name); !ok {
		return
	}
	id, ok := ruleID(w, r)
	if !ok {
		return
	}
	rule, err := a.Store.RuleByID(r.Context(), name, id)
	if err != nil {
		a.ruleFail(w, err)
		return
	}
	if err := a.Store.DeleteRule(r.Context(), name, id); err != nil {
		a.ruleFail(w, err)
		return
	}
	a.event(r.Context(), name, "Deleted the alert rule "+rule.Name, "", "")
	w.WriteHeader(http.StatusNoContent)
}
