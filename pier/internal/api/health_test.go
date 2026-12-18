package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pier/internal/build"
	"pier/internal/deploy"
	"pier/internal/router"
	"pier/internal/store"
)

func TestParseDockerSize(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"0B", 0, true},
		{"512B", 512, true},
		{"12.5kB", 12500, true},
		{"428MB", 428_000_000, true},
		{"1.5GB", 1_500_000_000, true},
		{"2GiB", 2 * 1024 * 1024 * 1024, true},
		{"not-a-size", 0, false},
	}
	for _, c := range cases {
		got, ok := parseDockerSize(c.in)
		if ok != c.ok || got != c.want {
			t.Fatalf("parseDockerSize(%q) = (%d, %v), want (%d, %v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

// With Docker away the containers of removed previews can't be removed, but
// their files still are: the rows are gone, so nothing would come back for
// them. The container's record stays, to be tried again.
func TestCleanupRemovesFilesWithoutDocker(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	st, err := store.Open(filepath.Join(root, "pier.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if _, err := st.EnsureProject(ctx, "docs"); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-31 * 24 * time.Hour)
	if err := st.CreateDeployment(ctx, store.Deployment{ID: "aaaaaa", Project: "docs", Target: store.TargetPreview, Status: store.Ready, CreatedAt: old}); err != nil {
		t.Fatal(err)
	}
	if err := st.TrackApp(ctx, "aaaaaa", "pier-docs-aaaaaa"); err != nil {
		t.Fatal(err)
	}
	dep := &deploy.Deployer{Store: st, Deployments: filepath.Join(root, "deployments"), Sources: filepath.Join(root, "sources"), Logs: filepath.Join(root, "logs")}
	files := []string{filepath.Join(dep.Deployments, "aaaaaa", "index.html"), filepath.Join(dep.Sources, "aaaaaa.tar.gz"), filepath.Join(dep.Logs, "aaaaaa.log")}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("kept too long"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.QueuePreviewCleanup(ctx); err != nil {
		t.Fatal(err)
	}
	if err := dep.CleanupApps(ctx); err == nil {
		t.Fatal("the app clean-up should fail without a runtime, or this test shows nothing")
	}
	a := &API{Store: st, Deployer: dep, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if err := a.finishFiles(ctx); err != nil {
		t.Fatalf("finishFiles: %v", err)
	}
	for _, f := range files {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Errorf("%s is still there (%v)", f, err)
		}
	}
	if n, err := st.CleanupCount(ctx); n != 0 || err != nil {
		t.Errorf("%d previews still counted for clean-up, %v", n, err)
	}
	if apps, err := st.UnusedApps(ctx); err != nil || len(apps) != 1 {
		t.Errorf("the container should stay recorded for a later try: %v, %v", apps, err)
	}
}

// under is the measurement under way, so a test can wait for its end.
func (m *meter) under() chan struct{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}

func TestMeterMeasuresOneAtATimeAndKeepsTheLastSize(t *testing.T) {
	ctx := context.Background()
	m := &meter{every: time.Hour, wait: time.Millisecond}
	var started atomic.Int32
	var answer atomic.Pointer[int64]
	release := make(chan struct{})
	measure := func() *int64 {
		started.Add(1)
		<-release
		return answer.Load()
	}
	finish := func(v *int64) {
		t.Helper()
		done := m.under()
		if done == nil {
			t.Fatal("no measurement is running")
		}
		answer.Store(v)
		release <- struct{}{}
		<-done
	}
	size := func(v int64) *int64 { return &v }
	is := func(got *int64, want int64) bool { return got != nil && *got == want }

	// Nothing is known and the measurement is slow: every request gets
	// "unknown" after a moment, and they share the one measurement.
	for i := 0; i < 5; i++ {
		if got := m.size(ctx, measure); got != nil {
			t.Fatalf("a size before any measurement ended: %d", *got)
		}
	}
	finish(size(42))
	if n := started.Load(); n != 1 {
		t.Fatalf("%d measurements started for 5 requests, want 1", n)
	}

	// The answer stands for a while: no measuring on every request.
	for i := 0; i < 5; i++ {
		if got := m.size(ctx, measure); !is(got, 42) {
			t.Fatalf("got %v, want 42", got)
		}
	}
	if n := started.Load(); n != 1 {
		t.Fatalf("%d measurements started while the last one stood, want 1", n)
	}

	// When it's due again the last size is served while the new one runs.
	m.every = 0
	for i := 0; i < 5; i++ {
		if got := m.size(ctx, measure); !is(got, 42) {
			t.Fatalf("got %v while measuring again, want the last size, 42", got)
		}
	}
	m.every = time.Hour
	finish(size(43))
	if got := m.size(ctx, measure); !is(got, 43) || started.Load() != 2 {
		t.Fatalf("got %v from %d measurements, want 43 from 2", got, started.Load())
	}

	// After the cache is cleared the old size is wrong: it's measured again,
	// and a measurement that fails is unknown, not tried on every request.
	m.forget()
	if got := m.size(ctx, measure); got != nil {
		t.Fatalf("a size after forget: %d", *got)
	}
	finish(nil)
	if got := m.size(ctx, measure); got != nil || started.Load() != 3 {
		t.Fatalf("after a failed measurement: size %v, %d started, want unknown and 3", got, started.Load())
	}
}

// Each API measures its own builder's cache: what one measures or forgets
// doesn't reach another.
func TestEachAPIHasItsOwnCacheMeter(t *testing.T) {
	ctx := context.Background()
	var a, b API
	if m := a.cacheSize.get(); m != a.cacheSize.get() || m.every != 5*time.Minute || m.wait != 2*time.Second {
		t.Fatalf("the meter should be made once, measuring every 5 minutes: %+v", m)
	}
	n := int64(42)
	if got := a.cacheSize.get().size(ctx, func() *int64 { return &n }); got == nil || *got != 42 {
		t.Fatalf("got %v, want 42", got)
	}
	if got := b.cacheSize.get().size(ctx, func() *int64 { return nil }); got != nil {
		t.Fatalf("another API's size reached this one: %d", *got)
	}
	b.cacheSize.get().forget()
	again := func() *int64 { t.Error("the size was measured again after another API forgot its own"); return nil }
	if got := a.cacheSize.get().size(ctx, again); got == nil || *got != 42 {
		t.Fatalf("got %v, want the 42 that still stands", got)
	}
}

// fakeDocker puts a docker in PATH that writes down what it was asked and
// then runs script, and returns where the calls are written.
func fakeDocker(t *testing.T, script string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell")
	}
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	body := "#!/bin/sh\necho \"$*\" >> '" + calls + "'\n" + script + "\n"
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return calls
}

// The mountpoint is one pierd can't read, as for a service that isn't root.
const fakeVolume = `volume) echo /nonexistent/docker/volumes/pier-build-cache/_data ;;`

func TestMeasureCacheReadsDu(t *testing.T) {
	calls := fakeDocker(t, `case "$1" in `+fakeVolume+` run) printf '2048\t/cache\n' ;; esac`)
	got := measureCache("pier-build-cache", "node:22-slim", 10*time.Second)
	if got == nil || *got != 2048*1024 {
		t.Fatalf("got %v, want 2048 KiB", got)
	}
	asked, _ := os.ReadFile(calls)
	if !strings.Contains(string(asked), "run --name pier-build-cache-size ") || strings.Contains(string(asked), "rm -f") {
		t.Fatalf("docker was asked:\n%s", asked)
	}
}

// A measurement that takes too long is given up, and giving up on the docker
// command doesn't stop the container: it has to be removed by name.
func TestMeasureCacheStopsTheContainerItGaveUpOn(t *testing.T) {
	calls := fakeDocker(t, `case "$1" in `+fakeVolume+` run) exec sleep 30 ;; esac`)
	start := time.Now()
	if got := measureCache("pier-build-cache", "node:22-slim", 300*time.Millisecond); got != nil {
		t.Fatalf("got %d from a measurement that never ended", *got)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Fatalf("giving up took %v", took)
	}
	asked, _ := os.ReadFile(calls)
	if !strings.Contains(string(asked), "run --name pier-build-cache-size ") || !strings.Contains(string(asked), "rm -f pier-build-cache-size\n") {
		t.Fatalf("docker was asked:\n%s", asked)
	}
}

func newCleanupTestAPI(t *testing.T, dockerBuilds bool) (*API, string) {
	t.Helper()
	root := t.TempDir()
	st, err := store.Open(filepath.Join(root, "pier.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	caddy := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
	}))
	t.Cleanup(caddy.Close)
	dep := &deploy.Deployer{
		Store:       st,
		Deployments: filepath.Join(root, "deployments"),
		Sources:     filepath.Join(root, "sources"),
		Logs:        filepath.Join(root, "logs"),
		Repos:       filepath.Join(root, "repos"),
		PierHost:    "pier.localhost",
		Domain:      "pier.localhost",
		Router:      router.Caddy{Admin: caddy.URL},
	}
	if dockerBuilds {
		dep.Runner = build.Docker{Image: "node:22-slim", CacheVolume: "pier-build-cache"}
	}
	a := &API{
		Store:    st,
		Deployer: dep,
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	return a, root
}

func TestDockerDiskMeterCachesAndForgets(t *testing.T) {
	var m dockerDiskMeter
	var calls atomic.Int32
	v1, v2 := int64(100), int64(200)
	measure := func() (*int64, *int64) {
		n := calls.Add(1)
		if n == 1 {
			return &v1, &v2
		}
		v3, v4 := int64(300), int64(400)
		return &v3, &v4
	}
	imgs, cache := m.read(context.Background(), measure)
	if imgs == nil || *imgs != 100 || cache == nil || *cache != 200 {
		t.Fatalf("first read = (%v, %v), want (100, 200)", imgs, cache)
	}
	imgs, cache = m.read(context.Background(), measure)
	if calls.Load() != 1 || imgs == nil || *imgs != 100 {
		t.Fatalf("cached read called measure %d times", calls.Load())
	}
	m.forget()
	imgs, cache = m.read(context.Background(), measure)
	if calls.Load() != 2 || imgs == nil || *imgs != 300 || cache == nil || *cache != 400 {
		t.Fatalf("after forget read = (%v, %v) calls=%d, want (300, 400) calls=2", imgs, cache, calls.Load())
	}
}

func TestHealthKeepsDockerPruneVisibleWhenDfFails(t *testing.T) {
	fakeDocker(t, `case "$1" in
		version) echo "27.3.1" ;;
		system) echo "daemon busy" >&2; exit 1 ;;
		volume) exit 1 ;;
	esac`)
	a, _ := newCleanupTestAPI(t, true)
	req := httptest.NewRequest(http.MethodGet, "/api/server", nil)
	rec := httptest.NewRecorder()
	a.health(rec, req)
	if rec.Code != 200 {
		t.Fatalf("GET /api/server status = %d: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		DockerCache    bool `json:"docker_cache"`
		KeepProduction int  `json:"keep_production"`
		Items          []struct {
			Name  string `json:"name"`
			Bytes *int64 `json:"bytes"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.DockerCache {
		t.Fatal("docker_cache = false when docker system df failed; want true so Prune button stays visible")
	}
	if body.KeepProduction != store.KeepProductionHistory {
		t.Fatalf("keep_production = %d, want %d", body.KeepProduction, store.KeepProductionHistory)
	}
	var sawImages, sawBuildCache bool
	for _, it := range body.Items {
		if it.Name == "Docker images" {
			sawImages = true
		}
		if it.Name == "Docker build cache" {
			sawBuildCache = true
		}
	}
	if !sawImages || !sawBuildCache {
		t.Fatalf("missing Docker rows in items: %+v", body.Items)
	}
}

func TestCleanupDeploymentsRemovesOldAndPrunesImages(t *testing.T) {
	calls := fakeDocker(t, `exit 0`)
	a, _ := newCleanupTestAPI(t, true)
	ctx := context.Background()
	if _, err := a.Store.EnsureProject(ctx, "shop"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i, id := range []string{"a00001", "a00002", "a00003", "a00004", "a00005"} {
		if err := a.Store.CreateDeployment(ctx, store.Deployment{
			ID: id, Project: "shop", Branch: "main", Target: store.TargetProduction, Status: store.Ready,
			CreatedAt: now.Add(time.Duration(i-10) * time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(a.Deployer.Deployments, id, "index.html")
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(id), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.Store.SetAlias(ctx, store.Alias{Kind: store.KindProduction, Host: "shop.pier.localhost", Project: "shop", DeploymentID: "a00005"}); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/server/cleanup/deployments", nil)
	req.SetPathValue("kind", "deployments")
	rec := httptest.NewRecorder()
	a.cleanup(rec, req)
	if rec.Code != 200 {
		t.Fatalf("cleanup deployments status = %d: %s", rec.Code, rec.Body.String())
	}
	for _, removed := range []string{"a00001", "a00002"} {
		if _, err := os.Stat(filepath.Join(a.Deployer.Deployments, removed)); !os.IsNotExist(err) {
			t.Fatalf("%s directory still exists", removed)
		}
	}
	for _, kept := range []string{"a00003", "a00004", "a00005"} {
		if _, err := os.Stat(filepath.Join(a.Deployer.Deployments, kept, "index.html")); err != nil {
			t.Fatalf("%s directory was removed: %v", kept, err)
		}
	}
	asked, _ := os.ReadFile(calls)
	if !strings.Contains(string(asked), "image prune -f") {
		t.Fatalf("expected docker image prune -f, got:\n%s", asked)
	}
}

func TestCleanupDockerCacheSurfacesStderr(t *testing.T) {
	fakeDocker(t, `echo "ERROR: buildx plugin is not installed" >&2; exit 1`)
	a, _ := newCleanupTestAPI(t, true)
	req := httptest.NewRequest(http.MethodPost, "/api/server/cleanup/docker-cache", nil)
	req.SetPathValue("kind", "docker-cache")
	rec := httptest.NewRecorder()
	a.cleanup(rec, req)
	if rec.Code != 409 {
		t.Fatalf("status = %d, want 409: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "ERROR: buildx plugin is not installed") {
		t.Fatalf("response did not include Docker stderr: %s", rec.Body.String())
	}
}

func TestCleanupConcurrencyDoesNotBlockHealth(t *testing.T) {
	a, _ := newCleanupTestAPI(t, false)
	a.cleanupMu.Lock()
	defer a.cleanupMu.Unlock()

	// A second cleanup is immediately rejected with 409.
	creq := httptest.NewRequest(http.MethodPost, "/api/server/cleanup/previews", nil)
	creq.SetPathValue("kind", "previews")
	crec := httptest.NewRecorder()
	a.cleanup(crec, creq)
	if crec.Code != 409 || !strings.Contains(crec.Body.String(), "already running") {
		t.Fatalf("concurrent cleanup = %d %s, want 409 already running", crec.Code, crec.Body.String())
	}

	// Meanwhile GET /api/server still answers without blocking on cleanupMu.
	hreq := httptest.NewRequest(http.MethodGet, "/api/server", nil)
	hrec := httptest.NewRecorder()
	a.health(hrec, hreq)
	if hrec.Code != 200 {
		t.Fatalf("GET /api/server during cleanup = %d: %s", hrec.Code, hrec.Body.String())
	}
}
