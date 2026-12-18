package store

import (
	"context"
	"slices"
	"testing"
	"time"
)

func TestPreviewCleanupAndRetry(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	if _, err := s.EnsureProject(ctx, "docs"); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-31 * 24 * time.Hour)
	for _, spec := range []struct {
		id, target, status string
		at                 time.Time
	}{
		{"aaaaaa", TargetPreview, Ready, old}, {"bbbbbb", TargetPreview, Ready, old}, {"cccccc", TargetPreview, Ready, old},
		{"dddddd", TargetPreview, Ready, time.Now()}, {"eeeeee", TargetProduction, Ready, old}, {"ffffff", TargetPreview, Building, old},
	} {
		if err := s.CreateDeployment(ctx, Deployment{ID: spec.id, Project: "docs", Target: spec.target, Status: spec.status, CreatedAt: spec.at}); err != nil {
			t.Fatal(err)
		}
	}
	for _, a := range []Alias{
		{Kind: KindBranch, Host: "feat--docs.localhost", DeploymentID: "bbbbbb"},
		{Kind: KindProduction, Host: "docs.localhost", DeploymentID: "cccccc"},
		{Kind: KindProduction, Host: "docs.localhost", DeploymentID: "eeeeee"},
	} {
		a.Project = "docs"
		if err := s.SetAlias(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		n, err := s.CleanupCount(ctx)
		if n != 1 || err != nil {
			t.Fatalf("count %d, %v", n, err)
		}
		if err := s.QueuePreviewCleanup(ctx); err != nil {
			t.Fatal(err)
		}
		ids, err := s.CleanupFiles(ctx)
		if !slices.Equal(ids, []string{"aaaaaa"}) || err != nil {
			t.Fatalf("queued %v, %v", ids, err)
		}
	}
	if err := s.CreateDeployment(ctx, Deployment{ID: "aaaaaa", Project: "docs"}); err == nil {
		t.Fatal("reused ID before cleanup finished")
	}
	// A build picks its ID with IDTaken, so it must see the pending cleanup
	// as well as the deployments that exist.
	taken := func(id string, want bool) {
		t.Helper()
		if got, err := s.IDTaken(ctx, id); got != want || err != nil {
			t.Fatalf("IDTaken(%s) = %v, %v; want %v", id, got, err, want)
		}
	}
	taken("aaaaaa", true)
	taken("bbbbbb", true)
	taken("999999", false)
	if err := s.FinishCleanup(ctx, "aaaaaa"); err != nil {
		t.Fatal(err)
	}
	taken("aaaaaa", false)
	n, err := s.CleanupCount(ctx)
	if n != 0 || err != nil {
		t.Fatalf("count %d after cleanup, %v", n, err)
	}
	ds, err := s.Deployments(ctx, "docs")
	if err != nil || len(ds) != 5 {
		t.Fatalf("lost protected history: %d, %v", len(ds), err)
	}
}

func TestPreviewCleanupReplacedAndGrace(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	if _, err := s.EnsureProject(ctx, "shop"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, d := range []Deployment{
		// Superseded preview on branch feat created minutes ago: removable immediately.
		{ID: "p10001", Project: "shop", Branch: "feat", Target: TargetPreview, Status: Ready, CreatedAt: now.Add(-5 * time.Minute)},
		// Active branch head on feat: always protected even if old.
		{ID: "p10002", Project: "shop", Branch: "feat", Target: TargetPreview, Status: Ready, CreatedAt: now.Add(-2 * time.Minute)},
		// Fresh unaliased CLI preview (<24h): protected.
		{ID: "p20001", Project: "shop", Branch: "solo", Target: TargetPreview, Status: Ready, CreatedAt: now.Add(-1 * time.Hour)},
		// Older unaliased CLI preview (>24h): removable.
		{ID: "p20002", Project: "shop", Branch: "stale", Target: TargetPreview, Status: Ready, CreatedAt: now.Add(-25 * time.Hour)},
		// Recent failed preview (<24h): protected.
		{ID: "p30001", Project: "shop", Branch: "broken", Target: TargetPreview, Status: Failed, CreatedAt: now.Add(-2 * time.Hour)},
		// Old failed preview (>24h): removable.
		{ID: "p30002", Project: "shop", Branch: "broken", Target: TargetPreview, Status: Failed, CreatedAt: now.Add(-26 * time.Hour)},
	} {
		if err := s.CreateDeployment(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetAlias(ctx, Alias{Kind: KindBranch, Host: "feat--shop.localhost", Project: "shop", DeploymentID: "p10002"}); err != nil {
		t.Fatal(err)
	}
	n, err := s.CleanupCount(ctx)
	if err != nil || n != 3 {
		t.Fatalf("CleanupCount = %d, %v; want 3", n, err)
	}
	if err := s.QueuePreviewCleanup(ctx); err != nil {
		t.Fatal(err)
	}
	ids, err := s.CleanupFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(ids)
	want := []string{"p10001", "p20002", "p30002"}
	if !slices.Equal(ids, want) {
		t.Fatalf("queued preview IDs = %v, want %v", ids, want)
	}
}

func TestOldDeploymentCleanupKeepsLatestAndLive(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	for _, p := range []string{"shop", "docs"} {
		if _, err := s.EnsureProject(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	// shop: 5 ready production deployments (plus a promoted preview older than top 3),
	// 1 recent failed production (<24h), and 1 old failed production (>24h).
	for i, id := range []string{"a00001", "a00002", "a00003", "a00004", "a00005"} {
		if err := s.CreateDeployment(ctx, Deployment{
			ID: id, Project: "shop", Branch: "main", Target: TargetProduction, Status: Ready,
			CreatedAt: now.Add(time.Duration(i-10) * time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.TrackApp(ctx, id, "pier-app-"+id); err != nil {
			t.Fatal(err)
		}
	}
	// Promoted preview that is older than the newest 3 production deploys.
	if err := s.CreateDeployment(ctx, Deployment{
		ID: "a00000", Project: "shop", Branch: "try", Target: TargetPreview, Status: Ready,
		CreatedAt: now.Add(-20 * time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAlias(ctx, Alias{Kind: KindProduction, Host: "shop.localhost", Project: "shop", DeploymentID: "a00000"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAlias(ctx, Alias{Kind: KindProduction, Host: "shop.localhost", Project: "shop", DeploymentID: "a00005"}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateDeployment(ctx, Deployment{
		ID: "af0001", Project: "shop", Branch: "main", Target: TargetProduction, Status: Failed,
		CreatedAt: now.Add(-1 * time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateDeployment(ctx, Deployment{
		ID: "af0002", Project: "shop", Branch: "main", Target: TargetProduction, Status: Failed,
		CreatedAt: now.Add(-30 * time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	// docs: 5 ready production deployments, rolled back so d00001 is live and d00005 is rolled_back_from.
	// Protected: d00001 (live), d00005/d00004/d00003 (latest 3 + rolled_back_from). Removable: d00002.
	for i, id := range []string{"d00001", "d00002", "d00003", "d00004", "d00005"} {
		if err := s.CreateDeployment(ctx, Deployment{
			ID: id, Project: "docs", Branch: "main", Target: TargetProduction, Status: Ready,
			CreatedAt: now.Add(time.Duration(i-10) * time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetAlias(ctx, Alias{Kind: KindProduction, Host: "docs.localhost", Project: "docs", DeploymentID: "d00001"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRolledBack(ctx, "docs", "d00005"); err != nil {
		t.Fatal(err)
	}

	// shop removes a00000, a00001, a00002, af0002 (4); docs removes d00002 (1) -> total 5.
	n, err := s.OldDeploymentCount(ctx)
	if err != nil || n != 5 {
		t.Fatalf("OldDeploymentCount = %d, %v; want 5", n, err)
	}
	// None of these are counted as disposable previews.
	if pn, err := s.CleanupCount(ctx); err != nil || pn != 0 {
		t.Fatalf("CleanupCount before deployment cleanup = %d, %v; want 0", pn, err)
	}
	if err := s.QueueDeploymentCleanup(ctx); err != nil {
		t.Fatal(err)
	}
	ids, err := s.CleanupFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(ids)
	want := []string{"a00000", "a00001", "a00002", "af0002", "d00002"}
	if !slices.Equal(ids, want) {
		t.Fatalf("queued deployment IDs = %v, want %v", ids, want)
	}
	// Removed server deployments appear in UnusedApps so CleanupApps drops their Docker containers/images.
	unused, err := s.UnusedApps(ctx)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(unused)
	if !slices.Equal(unused, []string{"pier-app-a00001", "pier-app-a00002"}) {
		t.Fatalf("UnusedApps = %v, want [pier-app-a00001 pier-app-a00002]", unused)
	}
	if n, err := s.OldDeploymentCount(ctx); err != nil || n != 0 {
		t.Fatalf("OldDeploymentCount after queue = %d, %v; want 0", n, err)
	}
}

func TestSharedLinksAndProjectOverrides(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	for _, name := range []string{"blog", "docs"} {
		if _, err := s.EnsureProject(ctx, name); err != nil {
			t.Fatal(err)
		}
	}
	v := SharedVariable{Name: "GREETING", Value: "sealed", Projects: []string{"blog", "docs"}, Production: true, Preview: true}
	if err := s.SaveShared(ctx, v, true, false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetVariable(ctx, Variable{Name: v.Name, Project: "blog", Scope: TargetProduction, Value: "own"}); err != nil {
		t.Fatal(err)
	}
	check := func(p, scope, want string) {
		t.Helper()
		rows, err := s.BuildVariables(ctx, p, scope)
		if err != nil {
			t.Fatal(err)
		}
		if want == "" && len(rows) == 0 {
			return
		}
		if len(rows) != 1 || rows[0].Value != want {
			t.Fatalf("%s/%s = %v", p, scope, rows)
		}
	}
	check("blog", TargetProduction, "own")
	check("blog", TargetPreview, "sealed")
	check("docs", TargetProduction, "sealed")
	// Edit links without replacing the original secret.
	v.Value = ""
	v.Projects = []string{"docs"}
	if err := s.SaveShared(ctx, v, false, false); err != nil {
		t.Fatal(err)
	}
	check("blog", TargetPreview, "")
	check("docs", TargetPreview, "sealed")
	v.Projects = []string{"missing"}
	if err := s.SaveShared(ctx, v, false, false); err == nil {
		t.Fatal("accepted a missing project")
	}
	check("docs", TargetPreview, "sealed")
	if err := s.SaveShared(ctx, v, false, true); err != nil {
		t.Fatal(err)
	}
	check("docs", TargetPreview, "")
	check("blog", TargetProduction, "own")
}

func TestResourceHistoryBucketsAndRetention(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	base := time.Now().Truncate(time.Hour)
	for _, p := range []ServerSample{
		{At: base.Add(-8 * 24 * time.Hour).UnixMilli(), CPU: 99},
		{At: base.Add(-time.Minute).UnixMilli(), CPU: 25},
		{At: base.UnixMilli(), CPU: 40},
		{At: base.Add(time.Minute).UnixMilli(), CPU: 80},
	} {
		if err := s.RecordSample(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	history, err := s.Samples(ctx, 0, time.Hour)
	if err != nil || len(history) != 2 || history[0].CPU != 25 || history[1].CPU != 60 {
		t.Fatalf("unexpected history %v, %v", history, err)
	}
}
