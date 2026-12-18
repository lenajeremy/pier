package rules

import (
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pier/internal/store"
)

func pts(start time.Time, vals ...any) []Point {
	out := []Point{}
	for i, v := range vals {
		p := Point{At: start.Add(time.Duration(i) * Step).UnixMilli()}
		if f, ok := v.(float64); ok {
			p.V = &f
		}
		out = append(out, p)
	}
	return out
}

func TestEpisodes(t *testing.T) {
	t0 := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	// Over at 12:02 for three points, then over again from 12:07 to the end.
	p := pts(t0, 1.0, 1.5, 2.5, 3.0, 2.2, 1.0, nil, 2.1, 2.4, 2.6)
	got := Episodes(p, Over, 2, 2*time.Minute)
	if len(got) != 2 {
		t.Fatalf("episodes: %+v", got)
	}
	if got[0].OverAt != t0.Add(2*Step).UnixMilli() || got[0].FiredAt != t0.Add(4*Step).UnixMilli() || got[0].EndedAt != t0.Add(5*Step).UnixMilli() || got[0].Peak != 3 {
		t.Errorf("first: %+v", got[0])
	}
	if got[1].FiredAt != t0.Add(9*Step).UnixMilli() || got[1].EndedAt != 0 || got[1].Peak != 2.6 {
		t.Errorf("second, still over: %+v", got[1])
	}
	// Too short to fire.
	if e := Episodes(pts(t0, 3.0, 3.0, 1.0), Over, 2, 5*time.Minute); len(e) != 1 || e[0].FiredAt != 0 {
		t.Errorf("short: %+v", e)
	}
	// Under a line: the peak is the lowest.
	if e := Episodes(pts(t0, 5.0, 0.0, 0.5, 5.0), Under, 1, 0); len(e) != 1 || e[0].Peak != 0 || e[0].FiredAt != t0.Add(Step).UnixMilli() {
		t.Errorf("under: %+v", e)
	}
}

func TestJudge(t *testing.T) {
	t0 := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	r := store.Rule{Op: Over, Threshold: 2, For: 300}
	if s, _, _ := Judge(pts(t0, 1.0, nil), r); s != store.RuleNoData {
		t.Errorf("no data: %s", s)
	}
	if s, _, v := Judge(pts(t0, 3.0, 1.0), r); s != store.RuleOK || *v != 1 {
		t.Errorf("ok: %s", s)
	}
	s, over, _ := Judge(pts(t0, 1.0, 1.0, 1.0, 1.0, 2.5, 2.6, 2.7), r)
	if s != store.RulePending || !over.Equal(t0.Add(4*Step)) {
		t.Errorf("pending: %s %v", s, over)
	}
	s, over, _ = Judge(pts(t0, 1.0, 2.1, 2.2, 2.3, 2.4, 2.5, 2.6), r)
	if s != store.RuleFiring || !over.Equal(t0.Add(Step)) {
		t.Errorf("firing: %s %v", s, over)
	}
	// Over for the whole window: it keeps the earlier crossing it had.
	r.State, r.OverSince = store.RuleFiring, t0.Add(-time.Hour)
	if _, over, _ := Judge(pts(t0, 3.0, 3.0), r); !over.Equal(r.OverSince) {
		t.Errorf("kept crossing: %v", over)
	}
}

func TestFormatAndWords(t *testing.T) {
	for _, c := range []struct {
		v    float64
		unit string
		want string
	}{
		{3.7, "seconds", "3.7 s"}, {2, "seconds", "2 s"}, {0.25, "seconds", "250 ms"}, {1500, "milliseconds", "1.5 s"},
		{0.05, "ratio", "5%"}, {0.0125, "ratio", "1.25%"}, {512e6, "bytes", "512 MB"}, {12.5, "per second", "12.5/s"}, {500, "", "500"}, {0, "", "0"},
	} {
		if got := Format(c.v, c.unit); got != c.want {
			t.Errorf("Format(%v, %q) = %q, want %q", c.v, c.unit, got, c.want)
		}
	}
	r := store.Rule{ID: 7, Project: "shop", Name: "Checkout is slow", What: "p95 response time of `POST /api/checkout`", Unit: "seconds", Op: Over, Threshold: 2, For: 300, Env: "production", Channels: []string{"email"}}
	v := 3.7
	e := Fired(r, &v, time.Now())
	if e.Title != "Firing: Checkout is slow" || e.Summary != "p95 response time of `POST /api/checkout` is 3.7 s, over 2 s for 5 minutes." || e.Env != "Production" || e.Key != "rule:7" {
		t.Errorf("fired: %+v", e)
	}
	at := time.Date(2026, 12, 2, 18, 21, 0, 0, time.Local)
	f := Fixed(r, store.RuleIncident{FiredAt: at.Add(-19 * time.Minute), Peak: 4.4}, at)
	if f.Title != "Fixed: Checkout is slow" || !strings.HasPrefix(f.Summary, "Back under 2 s at 18:21") || !strings.HasSuffix(f.Summary, ", after 19 minutes. The peak was 4.4 s.") || !f.Recovered() || !f.Timed {
		t.Errorf("fixed: %+v", f)
	}
	r.What = "requests a minute"
	if s := Fired(r, nil, time.Time{}).Summary; !strings.HasPrefix(s, "Requests a minute has been over") {
		t.Errorf("capital: %q", s)
	}
}

func TestFill(t *testing.T) {
	q := `sum(count_over_time({deployment_environment=~"$environment"} [1m]))`
	if got := Fill(q, ""); !strings.Contains(got, `=~".+"`) {
		t.Error(got)
	}
	if got := Fill(q, "preview"); !strings.Contains(got, `=~"preview"`) {
		t.Error(got)
	}
}

// A check that finds no telemetry records why, and a paused rule keeps
// its own state.
func TestCheckWithoutTelemetry(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "pier.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	if _, err := st.EnsureProject(ctx, "shop"); err != nil {
		t.Fatal(err)
	}
	r, err := st.SaveRule(ctx, store.Rule{Project: "shop", Name: "Slow", Source: "metrics", Query: "up", Op: Over, Threshold: 1, For: 60, Env: "production"})
	if err != nil {
		t.Fatal(err)
	}
	w := &Watcher{Store: st, Log: slog.New(slog.DiscardHandler)}
	got := w.Check(ctx, r)
	if got.State != store.RuleError || got.Error == "" {
		t.Fatalf("check: %+v", got)
	}
	if _, err := st.PauseRule(ctx, "shop", r.ID, true); err != nil {
		t.Fatal(err)
	}
	if got := w.Check(ctx, got); !got.Paused.IsZero() && got.State != "" {
		t.Errorf("paused rule changed: %+v", got)
	}
	if err := st.DeleteRule(ctx, "shop", r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.RuleByID(ctx, "shop", r.ID); err != store.ErrNoRule {
		t.Errorf("deleted: %v", err)
	}
}
