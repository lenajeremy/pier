package deploy

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pier/internal/apphost"
	"pier/internal/apphost/dockertest"
	"pier/internal/router"
	"pier/internal/store"
)

// shop is a project of server deployments whose containers live on a
// stand-in Docker engine.
type shop struct {
	t      *testing.T
	d      *Deployer
	engine *dockertest.Engine
	caddy  *atomic.Value // the last config loaded into the router
	addr   map[string]string
}

func newShop(t *testing.T) *shop {
	t.Helper()
	caddy, last := fakeCaddy(t)
	s := &shop{t: t, d: newDeployer(t, caddy), engine: dockertest.Start(t), caddy: last, addr: map[string]string{}}
	s.d.Apps = apphost.New(t.TempDir())
	if _, err := s.d.Store.EnsureProject(context.Background(), "shop"); err != nil {
		t.Fatal(err)
	}
	return s
}

// built records a server deployment that built minutes after the first one,
// with a container as an older Pier made it: running, and restarted always.
func (s *shop) built(id, branch, target string, minute int, c dockertest.Container) {
	s.t.Helper()
	ctx := context.Background()
	dep := store.Deployment{ID: id, Project: "shop", Branch: branch, Target: target, Status: store.Building, CreatedAt: time.Now().Add(time.Duration(minute-60) * time.Minute)}
	if err := s.d.Store.CreateDeployment(ctx, dep); err != nil {
		s.t.Fatal(err)
	}
	if err := s.d.Store.TrackApp(ctx, id, "pier-app-"+id); err != nil {
		s.t.Fatal(err)
	}
	dep.Status = store.Ready
	if err := s.d.Store.FinishDeployment(ctx, dep); err != nil {
		s.t.Fatal(err)
	}
	c.Name, c.Labels, c.Policy = "pier-app-"+id, s.d.Apps.Labels(), "always"
	s.addr[id] = s.engine.Add(c)
}

func (s *shop) point(kind, host, id string) {
	s.t.Helper()
	if err := s.d.Store.SetAlias(context.Background(), store.Alias{Kind: kind, Host: host, Project: "shop", DeploymentID: id}); err != nil {
		s.t.Fatal(err)
	}
}

func (s *shop) running(want ...string) {
	s.t.Helper()
	for i := range want {
		want[i] = "pier-app-" + want[i]
	}
	if got := s.engine.Running(); !slices.Equal(got, want) {
		s.t.Fatalf("running containers = %v, want %v", got, want)
	}
}

func (s *shop) route(host string) router.Route {
	s.t.Helper()
	routes, err := s.d.Routes(context.Background())
	if err != nil {
		s.t.Fatal(err)
	}
	i := slices.IndexFunc(routes, func(r router.Route) bool { return r.Host == host })
	if i < 0 {
		s.t.Fatalf("no route for %s", host)
	}
	return routes[i]
}

// Every push used to leave its container running for good. Only what an
// address serves and what a rollback needs at once may stay.
func TestStopSupersededKeepsWhatServes(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	up := dockertest.Container{Running: true}
	for i, id := range []string{"a00001", "a00002", "a00003", "a00004"} {
		s.built(id, "main", store.TargetProduction, i, up)
	}
	s.point(store.KindProduction, "shop.pier.localhost", "a00004")
	s.built("b00001", "feat", store.TargetPreview, 1, up)
	s.built("b00002", "feat", store.TargetPreview, 2, up)
	s.point(store.KindBranch, "feat--shop.pier.localhost", "b00002")
	if err := s.d.Sync(ctx); err != nil {
		t.Fatal(err)
	}

	// While Docker doesn't answer nothing is stopped, and it is tried again.
	s.engine.SetDown(true)
	if err := s.d.StopSuperseded(ctx, "shop"); err == nil {
		t.Fatal("stopping worked without Docker")
	}
	s.engine.SetDown(false)
	s.running("a00001", "a00002", "a00003", "a00004", "b00001", "b00002")
	if err := s.d.RetryStops(ctx); err != nil {
		t.Fatal(err)
	}

	// Only live production and the branch's newest preview stay running;
	// every older production deploy (including a00003) is killed immediately.
	s.running("a00004", "b00002")
	for _, id := range []string{"a00001", "a00002", "a00003", "b00001"} {
		if got := s.engine.Policy("pier-app-" + id); got != "unless-stopped" {
			t.Errorf("%s would start again at the next reboot: restart policy %q", id, got)
		}
		if got := s.engine.StopTimeout("pier-app-" + id); got != "0" {
			t.Errorf("%s stop timeout = %q, want 0", id, got)
		}
	}
	if r := s.route("shop.pier.localhost"); r.Upstream != s.addr["a00004"] || r.Unavailable {
		t.Fatalf("production route = %+v", r)
	}
	// A stopped deployment keeps its own address, which says so.
	if r := s.route("shop-a00001.pier.localhost"); !r.Unavailable || r.Upstream != "" {
		t.Fatalf("stopped deployment's route = %+v", r)
	}
	if cfg := s.caddy.Load().(string); !strings.Contains(cfg, "Application unavailable.") || strings.Contains(cfg, s.addr["a00001"]) {
		t.Fatalf("the router still proxies to a stopped container:\n%s", cfg)
	}

	// Nothing more to do, and nothing left to retry.
	before := len(s.engine.Calls())
	if err := s.d.StopSuperseded(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.d.RetryStops(ctx); err != nil || len(s.engine.Calls()) != before {
		t.Fatalf("a second sweep changed containers: %v, %v", s.engine.Calls()[before:], err)
	}
}

// A rollback to a stopped deployment starts it and waits for it to answer
// before production moves, and leaves production alone if it won't start.
func TestSetProductionStartsAStoppedDeployment(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	s.built("a00000", "main", store.TargetProduction, 0, dockertest.Container{Crashes: true})
	s.built("a00001", "main", store.TargetProduction, 1, dockertest.Container{})
	s.built("a00002", "main", store.TargetProduction, 2, dockertest.Container{Running: true})
	s.built("a00003", "main", store.TargetProduction, 3, dockertest.Container{Running: true})
	s.point(store.KindProduction, "shop.pier.localhost", "a00003")
	if err := s.d.Sync(ctx); err != nil {
		t.Fatal(err)
	}

	var servedWhileStarting atomic.Value
	s.engine.Probed = func(name string) {
		if name == "pier-app-a00001" {
			servedWhileStarting.Store(s.d.serving(ctx, "shop.pier.localhost"))
		}
	}
	if err := s.d.SetProduction(ctx, "shop", "a00001"); err != nil {
		t.Fatal(err)
	}
	if got := servedWhileStarting.Load(); got != "a00003" {
		t.Fatalf("production served %v while the stopped deployment was starting, want a00003", got)
	}
	s.running("a00001", "a00002", "a00003")
	if got := s.d.serving(ctx, "shop.pier.localhost"); got != "a00001" {
		t.Fatalf("production serves %s", got)
	}
	if cfg := s.caddy.Load().(string); !strings.Contains(cfg, s.addr["a00001"]) {
		t.Fatalf("the router doesn't proxy to the started container:\n%s", cfg)
	}

	err := s.d.SetProduction(ctx, "shop", "a00000")
	if !errors.Is(err, ErrNotRunning) || !strings.Contains(err.Error(), "exit code 23") {
		t.Fatalf("moving production to a process that crashes: %v", err)
	}
	if got := s.d.serving(ctx, "shop.pier.localhost"); got != "a00001" {
		t.Fatalf("production moved to %s, which doesn't run", got)
	}

	// Everything the move replaced stops immediately: only a00001 serves.
	if err := s.d.StopSuperseded(ctx, "shop"); err != nil {
		t.Fatal(err)
	}
	s.running("a00001")
}

// A new production deployment kills the previous one immediately, even if it
// was just restarted or woken.
func TestStopSupersededNowKillsReplacedImmediately(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	s.asleep(30 * time.Minute)
	up := dockertest.Container{Running: true}
	s.built("a00001", "main", store.TargetProduction, 1, up)
	s.point(store.KindProduction, "shop.pier.localhost", "a00001")
	if err := s.d.Restart(ctx, "a00001", "pier-app-a00001"); err != nil {
		t.Fatal(err)
	}
	s.built("a00002", "main", store.TargetProduction, 2, up)
	s.point(store.KindProduction, "shop.pier.localhost", "a00002")
	s.d.StopSupersededNow(ctx, "shop")
	s.running("a00002")
	if got := s.engine.StopTimeout("pier-app-a00001"); got != "0" {
		t.Fatalf("replaced container stop timeout = %q, want 0", got)
	}
}

// One slow answer from Docker must not turn every application into a 503.
// An application that doesn't start is removed, so what it printed goes into
// the build log first, tagged as its own words.
func TestBuildLogKeepsWhatAnApplicationPrinted(t *testing.T) {
	s := newShop(t)
	add := func(name, prints string) {
		s.engine.Add(dockertest.Container{Name: name, Labels: s.d.Apps.Labels(), Crashes: true, Prints: prints})
	}
	add("pier-app-crash", "Error: DATABASE_URL is not set\n  \n    at start (/app/server.js:3:9)")
	add("pier-app-quiet", "")
	for name, want := range map[string][]LogLine{
		"pier-app-crash": {
			{Tag: "deploy", Text: "it didn't start; the end of what it printed:"},
			{Tag: "app", Text: "Error: DATABASE_URL is not set"},
			{Tag: "app", Text: "    at start (/app/server.js:3:9)"},
		},
		"pier-app-quiet": {{Tag: "deploy", Text: "it didn't start, and it printed nothing"}},
		"pier-app-gone":  nil,
	} {
		var out strings.Builder
		over, cancel := context.WithCancel(context.Background())
		cancel() // the build ran out of time
		s.d.sayOutput(over, name, &out)
		var got []LogLine
		for _, line := range strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n") {
			if line != "" {
				got = append(got, parseLine(0, line))
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
	}
}

// An alert quotes a few lines of a failed build. They must hold the error an
// application printed, not the stack trace under it.
func TestAlertsQuoteTheErrorNotItsStack(t *testing.T) {
	s := newShop(t)
	s.d.Logs = t.TempDir()
	f, err := s.d.createLog("c00001")
	if err != nil {
		t.Fatal(err)
	}
	log := &timedLog{w: f, start: time.Now()}
	say(log, "app", "Error: DATABASE_URL is not set")
	for i := range 30 {
		say(log, "app", "    at step%d (/app/server.js:%d:1)", i, i)
	}
	say(log, "pier", "build failed after 4s: starting application")
	f.Close()
	got := s.d.lastLines(store.Deployment{ID: "c00001"})
	want := []string{"app     Error: DATABASE_URL is not set", "pier    build failed after 4s: starting application"}
	if !slices.Equal(got, want) {
		t.Fatalf("quoted %q, want %q", got, want)
	}
}

func TestRoutesKeepEndpointsWhenDockerDoesNotAnswer(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	s.built("a00001", "main", store.TargetProduction, 1, dockertest.Container{Running: true})
	s.point(store.KindProduction, "shop.pier.localhost", "a00001")
	if err := s.d.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	s.caddy.Store("")

	s.engine.SetDown(true)
	if r := s.route("shop.pier.localhost"); r.Upstream != s.addr["a00001"] || r.Unavailable {
		t.Fatalf("route while Docker is busy = %+v", r)
	}
	if err := s.d.syncRoutes(ctx, false); err != nil || s.caddy.Load() != "" {
		t.Fatalf("a failed probe reloaded the router: %v\n%s", err, s.caddy.Load())
	}

	// A container that is really gone is still noticed once Docker answers.
	s.engine.SetDown(false)
	if err := s.d.Apps.Stop(ctx, "pier-app-a00001"); err != nil {
		t.Fatal(err)
	}
	if r := s.route("shop.pier.localhost"); !r.Unavailable {
		t.Fatalf("route to a stopped container = %+v", r)
	}
}

// One failing container removal must not block cleaning up the rest of the
// unused containers and images, and image removal forces untagging of the
// deployment's unique name:app reference.
func TestCleanupAppsContinuesPastErrorsAndForcesImageUntag(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	// First unused container is owned by a different Pier instance so Host.Remove refuses it.
	s.engine.Add(dockertest.Container{Name: "pier-app-e00001", Labels: map[string]string{"pier.owner": "other"}})
	// Second unused container is owned by this Pier instance and should still be removed.
	s.engine.Add(dockertest.Container{Name: "pier-app-e00002", Labels: s.d.Apps.Labels()})
	for _, id := range []string{"e00001", "e00002"} {
		if err := s.d.Store.TrackApp(ctx, id, "pier-app-"+id); err != nil {
			t.Fatal(err)
		}
	}

	err := s.d.CleanupApps(ctx)
	if err == nil || !strings.Contains(err.Error(), "owned by another instance") {
		t.Fatalf("CleanupApps err = %v, want ownership refusal", err)
	}
	// e00002 was still removed and forgotten even though e00001 failed.
	unused, err := s.d.Store.UnusedApps(ctx)
	if err != nil || !slices.Equal(unused, []string{"pier-app-e00001"}) {
		t.Fatalf("remaining UnusedApps = %v, %v; want [pier-app-e00001]", unused, err)
	}
	calls := s.engine.Calls()
	if !slices.Contains(calls, "remove pier-app-e00002") {
		t.Fatalf("expected remove pier-app-e00002 in calls: %v", calls)
	}
	if !slices.Contains(calls, "rmi pier-app-e00002:app force=1") {
		t.Fatalf("expected forced image untag in calls: %v", calls)
	}
}
