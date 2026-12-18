package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"pier/internal/apphost"
	"pier/internal/deploy"
	"pier/internal/names"
	"pier/internal/store"
)

func validProject(name string) bool { return names.ValidProject(name) }

// projectNames are the names a request's project goes by: the one in the
// address, which may be one it had before, and the one it has now.
type projectNames struct{ asked, called string }

// resolveProject finds the project a request's address names. From here on
// {project} is the key everything is filed under, so no handler looks
// anything up by a name that can change. calledName is the name to show.
// A name that can't be a project's is left for the handler to refuse.
func (a *API) resolveProject(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	asked := r.PathValue("project")
	if !validProject(asked) {
		return r, true
	}
	p, err := a.Store.FindProject(r.Context(), asked)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "there's no project called " + asked})
		return r, false
	}
	if err != nil {
		a.fail(w, err)
		return r, false
	}
	r = r.WithContext(context.WithValue(r.Context(), projectKey, projectNames{asked: asked, called: p.Name}))
	r.SetPathValue("project", p.Key)
	return r, true
}

// calledName is what the request's project is called now.
func calledName(r *http.Request) string {
	if n, ok := r.Context().Value(projectKey).(projectNames); ok {
		return n.called
	}
	return r.PathValue("project")
}

// askedName is the project's name as the request's address has it.
func askedName(r *http.Request) string {
	if n, ok := r.Context().Value(projectKey).(projectNames); ok {
		return n.asked
	}
	return r.PathValue("project")
}

// namesOf is what the projects filed under keys are called, in order.
func namesOf(called map[string]string, keys []string) []string {
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		if n := called[k]; n != "" {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// Deployment roles: what a deployment is to its project right now.
const (
	RoleProduction = "production" // production's address points at it
	RolePreview    = "preview"    // a branch's address points at it
	RoleBuilding   = "building"
	RoleFailed     = "failed"
	RoleKept       = "kept" // built, and still reachable at its own address
)

// Deployment is a deployment as the dashboard shows it.
type Deployment struct {
	store.Deployment
	// Called is the project's name. It's the "project" anyone reads, in
	// place of the key the deployment is filed under.
	Called string `json:"project"`
	Role   string `json:"role"`
	Host   string `json:"host"` // its own permanent address; empty if it didn't build
	URL    string `json:"url"`
}

// Address is one address of a project and what it serves.
type Address struct {
	Host       string      `json:"host"`
	URL        string      `json:"url"`
	Kind       string      `json:"kind"` // production, branch or deployment
	Branch     string      `json:"branch,omitempty"`
	UpdatedAt  time.Time   `json:"updated_at"`
	Deployment *Deployment `json:"deployment,omitempty"`
}

// projectState is everything known about one project, worked out once.
type projectState struct {
	key              string // what it's filed under
	name             string // what it's called
	label            string // production's name under the base domain
	productionBranch string
	rolledBackFrom   string
	deployments      []Deployment // newest first
	production       *Address
	branches         []Address // newest first
}

func (a *API) loadProject(r *http.Request, key string, aliases []store.Alias) (projectState, error) {
	ps := projectState{key: key, name: key, label: key, productionBranch: a.Deployer.ProductionBranch}
	if p, err := a.Store.Project(r.Context(), key); err == nil {
		ps.name, ps.label = p.Name, p.Label()
		if p.ProductionBranch != "" {
			ps.productionBranch = p.ProductionBranch
		}
		ps.rolledBackFrom = p.RolledBackFrom
	}
	ds, err := a.Store.Deployments(r.Context(), key)
	if err != nil {
		return ps, err
	}
	for i := range ds {
		if ds[i].Target == "" { // built before deployments had a target
			ds[i].Target = store.TargetPreview
			if ds[i].Branch == ps.productionBranch {
				ds[i].Target = store.TargetProduction
			}
		}
	}
	pointed := map[string]string{} // deployment ID -> role
	for _, al := range aliases {
		if al.Project != key {
			continue
		}
		if al.Kind == store.KindProduction {
			pointed[al.DeploymentID] = RoleProduction
		} else if pointed[al.DeploymentID] == "" {
			pointed[al.DeploymentID] = RolePreview
		}
	}
	byID := map[string]int{}
	for _, d := range ds {
		dep := Deployment{Deployment: d, Called: ps.name}
		switch {
		case d.Status == store.Building:
			dep.Role = RoleBuilding
		case d.Status == store.Failed:
			dep.Role = RoleFailed
		case pointed[d.ID] != "":
			dep.Role = pointed[d.ID]
		default:
			dep.Role = RoleKept
		}
		if d.Status == store.Ready {
			dep.Host = d.Host(a.Deployer.Domain)
			dep.URL = a.Deployer.URL(dep.Host)
		}
		byID[d.ID] = len(ps.deployments)
		ps.deployments = append(ps.deployments, dep)
	}
	for _, al := range aliases {
		if al.Project != key {
			continue
		}
		addr := Address{Host: al.Host, URL: a.Deployer.URL(al.Host), Kind: al.Kind, Branch: al.Branch, UpdatedAt: al.UpdatedAt}
		if i, ok := byID[al.DeploymentID]; ok {
			d := ps.deployments[i]
			addr.Deployment = &d
		}
		if al.Kind == store.KindProduction {
			ps.production = &addr
		} else {
			ps.branches = append(ps.branches, addr)
		}
	}
	sort.SliceStable(ps.branches, func(i, j int) bool { return ps.branches[i].UpdatedAt.After(ps.branches[j].UpdatedAt) })
	// The latest preview is a preview even when no branch points at it, as
	// with pier deploy's previews, which only have their own address.
	if lp := ps.latestPreview(); lp != nil && lp.Deployment != nil {
		if i, ok := byID[lp.Deployment.ID]; ok && ps.deployments[i].Role == RoleKept {
			ps.deployments[i].Role = RolePreview
			lp.Deployment.Role = RolePreview
		}
	}
	return ps, nil
}

// latestPreview is the newest preview that built: at its branch's address
// if a branch points at it, or else at its own.
func (ps projectState) latestPreview() *Address {
	for _, d := range ps.deployments {
		if d.Target != store.TargetPreview || d.Status != store.Ready {
			continue
		}
		for _, b := range ps.branches {
			if b.Deployment != nil && b.Deployment.ID == d.ID {
				return &b
			}
		}
		dep := d
		return &Address{Host: d.Host, URL: d.URL, Kind: "deployment", Branch: d.Branch, UpdatedAt: d.CreatedAt, Deployment: &dep}
	}
	return nil
}

// status sums a project up in one word, for its swatch and its row:
// building, live, failed (the newest production build failed, or nothing
// ever built), or none.
func (ps projectState) status() string {
	for _, d := range ps.deployments {
		if d.Status == store.Building {
			return "building"
		}
	}
	for _, d := range ps.deployments {
		if d.Target == store.TargetProduction {
			if d.Status == store.Failed {
				return "failed"
			}
			break
		}
	}
	if ps.production != nil {
		return "live"
	}
	if len(ps.deployments) > 0 && ps.deployments[0].Status == store.Failed {
		return "failed"
	}
	return "none"
}

func (a *API) projects(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	keys, err := a.Store.Projects(ctx)
	if err != nil {
		a.fail(w, err)
		return
	}
	aliases, err := a.Store.Aliases(ctx)
	if err != nil {
		a.fail(w, err)
		return
	}
	out := []map[string]any{}
	for _, key := range keys {
		ps, err := a.loadProject(r, key, aliases)
		if err != nil {
			a.fail(w, err)
			return
		}
		host := names.Production(ps.label, a.Deployer.Domain)
		p := map[string]any{
			"name": ps.name, "address": host, "url": a.Deployer.URL(host),
			"status": ps.status(), "deployments": len(ps.deployments),
			"latest": nil, "production": nil,
		}
		if len(ps.deployments) > 0 {
			p["latest"] = ps.deployments[0]
		}
		if ps.production != nil {
			p["production"] = ps.production.Deployment
		}
		out = append(out, p)
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": out})
}

// project is everything the project's Deployments tab shows.
func (a *API) project(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("project")
	ps, ok := a.findProject(w, r, name)
	if !ok {
		return
	}
	host := names.Production(ps.label, a.Deployer.Domain)
	var containerStatus *apphost.ContainerStatus
	var health *store.Health
	if ps.production != nil && ps.production.Deployment != nil && ps.production.Deployment.Runtime != "" && a.Deployer.Apps != nil {
		sctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		if st, err := a.Deployer.Apps.Status(sctx, ps.production.Deployment.Runtime); err == nil {
			containerStatus = &st
		}
		cancel()
		health = a.healthOf(r.Context(), ps.production.Deployment.ID)
	}
	// A project GitHub deploys says what's waiting to build, so the page can
	// show an import's first build coming before it has a record.
	var github any
	if linked, queued, approval, err := a.Store.GitHubWaiting(r.Context(), name); err == nil && linked {
		repo := ""
		if p, err := a.Store.Project(r.Context(), name); err == nil {
			repo = p.Repo
		}
		github = map[string]any{"repo": repo, "queued": queued, "approval": approval}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name": ps.name, "address": host, "url": a.Deployer.URL(host),
		"github":            github,
		"production_branch": ps.productionBranch,
		"rolled_back_from":  ps.rolledBackFrom,
		"rollback_to":       ps.rollbackTarget(),
		"status":            ps.status(),
		"production":        ps.production,
		"container":         containerStatus,
		"health":            health,
		"preview":           ps.latestPreview(),
		"branches":          nonNil(ps.branches),
		"deployments":       nonNil(ps.deployments),
		"stats":             buildStats(ps.deployments),
	})
}

// findProject loads a project, or answers 404 if there's no such project.
func (a *API) findProject(w http.ResponseWriter, r *http.Request, name string) (projectState, bool) {
	if !validProject(name) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that isn't a project name"})
		return projectState{}, false
	}
	all, err := a.Store.Projects(r.Context())
	if err != nil {
		a.fail(w, err)
		return projectState{}, false
	}
	if !slices.Contains(all, name) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "there's no project called " + name})
		return projectState{}, false
	}
	aliases, err := a.Store.Aliases(r.Context())
	if err != nil {
		a.fail(w, err)
		return projectState{}, false
	}
	ps, err := a.loadProject(r, name, aliases)
	if err != nil {
		a.fail(w, err)
		return projectState{}, false
	}
	return ps, true
}

type buildBar struct {
	ID     string `json:"id"`
	MS     int64  `json:"ms"`
	Status string `json:"status"`
}

// buildStats feeds the summary strip: the last 14 finished builds, their
// median time, and what's kept on disk.
func buildStats(ds []Deployment) map[string]any {
	var bars []buildBar
	var kept int
	var bytes int64
	for _, d := range ds {
		if d.Status == store.Ready {
			kept++
			bytes += d.Bytes
		}
		if d.Status != store.Building && len(bars) < 14 {
			bars = append(bars, buildBar{ID: d.ID, MS: d.BuildMS, Status: d.Status})
		}
	}
	slices.Reverse(bars) // oldest first, as the bars read left to right
	var times []int64
	failed := 0
	for _, b := range bars {
		times = append(times, b.MS)
		if b.Status == store.Failed {
			failed++
		}
	}
	var median int64
	if len(times) > 0 {
		slices.Sort(times)
		median = times[len(times)/2]
		if len(times)%2 == 0 {
			median = (times[len(times)/2-1] + times[len(times)/2]) / 2
		}
	}
	return map[string]any{
		"builds": nonNil(bars), "median_ms": median, "failed": failed,
		"kept": kept, "bytes": bytes,
	}
}

// deployments is the CLI's list of a project's deployments, newest first.
func (a *API) deployments(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("project")
	ps, ok := a.findProject(w, r, name)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"project": ps.name, "deployments": nonNil(ps.deployments)})
}

// deployment is one deployment's page: its details and every address that
// serves it.
func (a *API) deployment(w http.ResponseWriter, r *http.Request) {
	name, id := r.PathValue("project"), r.PathValue("id")
	ps, ok := a.findProject(w, r, name)
	if !ok {
		return
	}
	i := slices.IndexFunc(ps.deployments, func(d Deployment) bool { return d.ID == id })
	if i < 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": ps.name + " has no deployment " + id})
		return
	}
	d := ps.deployments[i]
	addrs := []Address{}
	if ps.production != nil && ps.production.Deployment != nil && ps.production.Deployment.ID == id {
		addrs = append(addrs, Address{Host: ps.production.Host, URL: ps.production.URL, Kind: store.KindProduction, UpdatedAt: ps.production.UpdatedAt})
	}
	for _, b := range ps.branches {
		if b.Deployment != nil && b.Deployment.ID == id {
			addrs = append(addrs, Address{Host: b.Host, URL: b.URL, Kind: store.KindBranch, Branch: b.Branch, UpdatedAt: b.UpdatedAt})
		}
	}
	if d.Host != "" {
		addrs = append(addrs, Address{Host: d.Host, URL: d.URL, Kind: "deployment"})
	}
	var containerStatus *apphost.ContainerStatus
	var health *store.Health
	if d.Runtime != "" && d.Status == store.Ready && a.Deployer.Apps != nil {
		sctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		if st, err := a.Deployer.Apps.Status(sctx, d.Runtime); err == nil {
			containerStatus = &st
		}
		cancel()
		// Only what production serves is checked.
		if d.Role == RoleProduction {
			health = a.healthOf(r.Context(), d.ID)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"deployment": d, "addresses": addrs, "container": containerStatus, "health": health})
}

// deploymentLog returns a build's log from line `from` onwards, so the
// dashboard can follow a build by asking for what's new.
func (a *API) deploymentLog(w http.ResponseWriter, r *http.Request) {
	name, id := r.PathValue("project"), r.PathValue("id")
	ps, ok := a.findProject(w, r, name)
	if !ok {
		return
	}
	i := slices.IndexFunc(ps.deployments, func(d Deployment) bool { return d.ID == id })
	if i < 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": ps.name + " has no deployment " + id})
		return
	}
	hide, err := a.valueHider(r, name)
	if err != nil {
		a.fail(w, err)
		return
	}
	hideAll := func(lines []deploy.LogLine) []deploy.LogLine {
		for i := range lines {
			lines[i].Text = hide(lines[i].Text)
		}
		return nonNil(lines)
	}
	if r.URL.Query().Get("follow") == "1" {
		tail, _ := strconv.Atoi(r.URL.Query().Get("tail"))
		if tail <= 0 {
			tail = 100
		}
		send := logStream(w)
		err := a.Deployer.FollowLog(r.Context(), id, tail, func(lines []deploy.LogLine) error { return send(map[string]any{"lines": hideAll(lines)}) })
		if err != nil {
			_ = send(map[string]string{"error": err.Error()})
			return
		}
		_ = send(map[string]bool{"done": true})
		return
	}
	from, _ := strconv.Atoi(r.URL.Query().Get("from"))
	lines, err := a.Deployer.ReadLog(id, max(from, 0))
	if errors.Is(err, deploy.ErrNoLog) {
		lines, err = nil, nil
	}
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"lines": hideAll(lines),
		"next":  max(from, 0) + len(lines),
		"done":  ps.deployments[i].Status != store.Building,
	})
}

// deploymentRuntimeLog returns recent stdout/stderr lines from a server
// deployment's running Docker container.
func (a *API) deploymentRuntimeLog(w http.ResponseWriter, r *http.Request) {
	name, id := r.PathValue("project"), r.PathValue("id")
	ps, ok := a.findProject(w, r, name)
	if !ok {
		return
	}
	i := slices.IndexFunc(ps.deployments, func(d Deployment) bool { return d.ID == id })
	if i < 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": ps.name + " has no deployment " + id})
		return
	}
	d := ps.deployments[i]
	if d.Runtime == "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This deployment serves static files and has no runtime container."})
		return
	}
	if a.Deployer.Apps == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Application runtime is unavailable."})
		return
	}
	hide, err := a.valueHider(r, name)
	if err != nil {
		a.fail(w, err)
		return
	}
	tail, _ := strconv.Atoi(r.URL.Query().Get("tail"))
	since := strings.TrimSpace(r.URL.Query().Get("since"))
	if r.URL.Query().Get("follow") == "1" {
		rc, tty, err := a.Deployer.Apps.OpenLogs(r.Context(), d.Runtime, tail, since, true)
		if errors.Is(err, apphost.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "The container for deployment " + id + " is no longer running."})
			return
		}
		if err != nil {
			a.fail(w, err)
			return
		}
		defer rc.Close()
		send := logStream(w)
		if send(map[string]any{"lines": []apphost.LogLine{}}) != nil {
			return
		}
		err = apphost.FollowLogLines(rc, tty, func(line apphost.LogLine) error {
			line.Text = hide(line.Text)
			return send(map[string]any{"lines": []apphost.LogLine{line}})
		})
		if err != nil {
			_ = send(map[string]string{"error": err.Error()})
			return
		}
		_ = send(map[string]bool{"done": true})
		return
	}
	lines, err := a.Deployer.Apps.Logs(r.Context(), d.Runtime, tail, since)
	if errors.Is(err, apphost.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "The container for deployment " + id + " is no longer running."})
		return
	}
	if err != nil {
		a.fail(w, err)
		return
	}
	for i := range lines {
		lines[i].Text = hide(lines[i].Text)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"runtime": d.Runtime,
		"lines":   nonNil(lines),
	})
}

// deploymentRestart restarts a running server deployment's Docker container
// without rebuilding its image, then re-syncs router endpoints.
func (a *API) deploymentRestart(w http.ResponseWriter, r *http.Request) {
	name, id := r.PathValue("project"), r.PathValue("id")
	ps, ok := a.findProject(w, r, name)
	if !ok {
		return
	}
	i := slices.IndexFunc(ps.deployments, func(d Deployment) bool { return d.ID == id })
	if i < 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": ps.name + " has no deployment " + id})
		return
	}
	d := ps.deployments[i]
	if d.Runtime == "" || d.Status != store.Ready {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Only ready server deployments can be restarted."})
		return
	}
	if a.Deployer.Apps == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Application runtime is unavailable."})
		return
	}
	if err := a.Deployer.Restart(r.Context(), d.ID, d.Runtime); err != nil {
		if errors.Is(err, apphost.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "The container for deployment " + id + " is no longer present."})
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Restart failed: " + err.Error()})
		return
	}
	if err := a.Deployer.Sync(r.Context()); err != nil {
		a.Log.Warn("sync router after container restart", "project", name, "deployment", id, "err", err)
	}
	st, _ := a.Deployer.Apps.Status(r.Context(), d.Runtime)
	a.event(r.Context(), name, "Restarted container", id, id)
	a.Log.Info("container restarted", "project", name, "deployment", id, "runtime", d.Runtime)
	writeJSON(w, http.StatusOK, map[string]any{"container": st})
}

// healthOf is how a production server did at its health checks, or nil
// before its first one.
func (a *API) healthOf(ctx context.Context, deployment string) *store.Health {
	h, ok, err := a.Store.HealthOf(ctx, deployment)
	if err != nil {
		if ctx.Err() == nil {
			a.Log.Warn("read health", "deployment", deployment, "err", err)
		}
		return nil
	}
	if !ok {
		return nil
	}
	h.Project = a.Store.ProjectName(ctx, h.Project)
	return &h
}

// favicon serves the icon of the project's production deployment, so the
// dashboard shows each project with its own icon. 404 when it has none.
func (a *API) favicon(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("project")
	ps, ok := a.findProject(w, r, name)
	if !ok {
		return
	}
	if ps.production == nil || ps.production.Deployment == nil {
		http.NotFound(w, r)
		return
	}
	root, err := os.OpenRoot(filepath.Join(a.Deployer.Deployments, ps.production.Deployment.ID))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	candidates := []struct{ file, contentType, csp string }{
		{"favicon.svg", "image/svg+xml", "default-src 'none'; style-src 'unsafe-inline'; sandbox"},
		{"favicon.png", "image/png", "default-src 'none'; sandbox"},
		{"favicon.ico", "image/x-icon", "default-src 'none'; sandbox"},
		{"apple-touch-icon.png", "image/png", "default-src 'none'; sandbox"},
		{"icon.svg", "image/svg+xml", "default-src 'none'; style-src 'unsafe-inline'; sandbox"},
		{"icon.png", "image/png", "default-src 'none'; sandbox"},
	}
	for _, c := range candidates {
		fi, err := root.Lstat(c.file)
		if err != nil || !fi.Mode().IsRegular() || fi.Size() >= 1<<20 {
			continue
		}
		f, err := root.Open(c.file)
		if err != nil {
			continue
		}
		defer f.Close()
		w.Header().Set("Content-Type", c.contentType)
		w.Header().Set("Cache-Control", "private, max-age=300")
		w.Header().Set("Content-Security-Policy", c.csp)
		http.ServeContent(w, r, c.file, fi.ModTime(), f)
		return
	}
	http.NotFound(w, r)
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
