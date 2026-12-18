package api

import (
	"errors"
	"net/http"
	"pier/internal/deploy"
	"pier/internal/store"
	"slices"
)

func (a *API) shared(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		rows, err := a.Store.SharedVariables(r.Context())
		if err != nil {
			a.fail(w, err)
			return
		}
		called, err := a.Store.ProjectNames(r.Context())
		if err != nil {
			a.fail(w, err)
			return
		}
		for i := range rows {
			rows[i].Projects = namesOf(called, rows[i].Projects)
		}
		writeJSON(w, 200, map[string]any{"variables": rows})
		return
	}
	create, remove := r.Method == "POST", r.Method == "DELETE"
	v := store.SharedVariable{Name: r.PathValue("name")}
	if !remove {
		req, ok := readVar(w, r, true)
		if !ok {
			return
		}
		if !create && v.Name != req.Name {
			writeJSON(w, 400, map[string]string{"error": "The variable name must match."})
			return
		}
		v.Name = req.Name
		v.Production = slices.Contains(req.Scopes, "production")
		v.Preview = slices.Contains(req.Scopes, "preview")
		for _, name := range req.Projects {
			p, err := a.Store.FindProject(r.Context(), name)
			if errors.Is(err, store.ErrNotFound) {
				writeJSON(w, 400, map[string]string{"error": "Choose an existing project."})
				return
			}
			if err != nil {
				a.fail(w, err)
				return
			}
			if !slices.Contains(v.Projects, p.Key) {
				v.Projects = append(v.Projects, p.Key)
			}
		}
		if create || !req.KeepValue {
			var err error
			v.Value, err = a.Deployer.Secrets.Seal(req.Value, deploy.SharedBinding(v.Name))
			if err != nil {
				a.fail(w, err)
				return
			}
		}
	}
	err := a.Store.SaveShared(r.Context(), v, create, remove)
	if errors.Is(err, store.ErrExists) {
		writeJSON(w, 409, map[string]string{"error": "A shared variable already uses this name."})
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, 404, map[string]string{"error": "This variable no longer exists."})
		return
	}
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"saved": true})
}
