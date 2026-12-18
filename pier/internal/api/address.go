package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"pier/internal/names"
	"pier/internal/store"
)

// deploymentShaped matches a name like blog-c19e77, which is how a
// deployment's own address starts.
var deploymentShaped = regexp.MustCompile(`^(.+)-[0-9a-f]{6}$`)

// badLabel says why p can't go by label, as its name or its address, or is
// empty when nothing about the label itself stops it. Whether another
// project has it is for the store to say.
func (a *API) badLabel(ctx context.Context, p store.Project, label string) string {
	switch {
	case !names.ValidProject(label):
		return "Use lowercase letters, numbers and single dashes, like my-site."
	case a.reserved(label):
		return label + " is the dashboard's own address. Choose another name."
	}
	// A name shaped like another project's deployment address would hide
	// that deployment behind this production.
	if m := deploymentShaped.FindStringSubmatch(label); m != nil {
		if other, err := a.Store.FindProject(ctx, m[1]); err == nil && other.Key != p.Key {
			return label + " looks like the address of one of " + other.Name + "'s deployments. Choose another name."
		}
	}
	return ""
}

// setAddress renames the address a project's production has under the base
// domain, so google-prep-os.example.com can become prep.example.com. Only
// production's address moves: previews and each deployment's own address
// keep the project's name, so links already shared keep working. The old
// address stops serving at once. An empty subdomain goes back to the
// project's name.
func (a *API) setAddress(w http.ResponseWriter, r *http.Request) {
	project := r.PathValue("project")
	p, err := a.Store.Project(r.Context(), project)
	if err != nil {
		a.fail(w, err)
		return
	}
	var req struct {
		Subdomain string `json:"subdomain"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Send the address's new name.", "field": "subdomain"})
		return
	}
	sub := strings.ToLower(strings.TrimSpace(req.Subdomain))
	if sub == p.Name {
		sub = ""
	}
	label := sub
	if label == "" {
		label = p.Name
	}
	if msg := a.badLabel(r.Context(), p, label); msg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": msg, "field": "subdomain"})
		return
	}
	old := names.Production(p.Label(), a.Deployer.Domain)
	host := names.Production(label, a.Deployer.Domain)
	if host == old {
		writeJSON(w, http.StatusOK, map[string]any{"host": host, "url": a.Deployer.URL(host)})
		return
	}
	err = a.Store.SetSubdomain(r.Context(), project, sub, host)
	if errors.Is(err, store.ErrTaken) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": host + " is already another project's or a custom domain's address.", "field": "subdomain"})
		return
	}
	if err != nil {
		a.fail(w, err)
		return
	}
	if err := a.Deployer.Sync(r.Context()); err != nil {
		a.Log.Warn("router behind after renaming an address; it will retry", "project", project, "err", err)
	}
	a.event(r.Context(), project, "Changed the address", "Production moved from "+old+" to "+host+".", "")
	a.Log.Info("production address renamed", "project", project, "from", old, "to", host)
	writeJSON(w, http.StatusOK, map[string]any{"host": host, "url": a.Deployer.URL(host)})
}

// renameProject gives a project another name. Its previews' addresses
// follow the name at once. Production's follows too when move_address says
// so, and by default unless the owner had given it a name of its own.
// Nothing else moves: containers, data, secrets and logs are filed under
// the project's key, and the deployments there are keep their own
// addresses. The old name keeps finding the project, in links, git remotes
// and linked folders, until another project takes it.
func (a *API) renameProject(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("project")
	p, err := a.Store.Project(r.Context(), key)
	if err != nil {
		a.fail(w, err)
		return
	}
	var req struct {
		Name        string `json:"name"`
		MoveAddress *bool  `json:"move_address"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Send the project's new name.", "field": "name"})
		return
	}
	name := strings.ToLower(strings.TrimSpace(req.Name))
	if msg := a.badLabel(r.Context(), p, name); msg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": msg, "field": "name"})
		return
	}
	move := p.Subdomain == ""
	if req.MoveAddress != nil {
		move = *req.MoveAddress
	}
	next, err := a.Store.RenameProject(r.Context(), key, name, move, a.Deployer.Domain)
	if errors.Is(err, store.ErrTaken) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": name + " is already another project's name or address.", "field": "name"})
		return
	}
	if err != nil {
		a.fail(w, err)
		return
	}
	from, to := names.Production(p.Label(), a.Deployer.Domain), names.Production(next.Label(), a.Deployer.Domain)
	if next.Name != p.Name || from != to {
		if err := a.Deployer.Sync(r.Context()); err != nil {
			a.Log.Warn("router behind after renaming a project; it will retry", "project", key, "err", err)
		}
		detail := p.Name + " is now " + next.Name
		if from != to {
			detail += ", at " + to
		}
		a.event(r.Context(), key, "Renamed the project", detail, "")
		a.Log.Info("project renamed", "project", key, "from", p.Name, "to", next.Name, "address", to)
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": next.Name, "address": to, "url": a.Deployer.URL(to), "old_address": from})
}
