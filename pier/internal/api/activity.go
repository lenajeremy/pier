package api

import (
	"context"
	"net/http"
	"strconv"
)

func (a *API) activity(w http.ResponseWriter, r *http.Request) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	// A project that's gone left its activity under its name.
	project := r.URL.Query().Get("project")
	if p, err := a.Store.FindProject(r.Context(), project); err == nil {
		project = p.Key
	}
	es, err := a.Store.Events(r.Context(), project, before)
	if err != nil {
		a.fail(w, err)
		return
	}
	called, err := a.Store.ProjectNames(r.Context())
	if err != nil {
		a.fail(w, err)
		return
	}
	for i := range es {
		if n := called[es[i].Project]; n != "" {
			es[i].Project = n
		}
	}
	writeJSON(w, 200, map[string]any{"events": es})
}

// event records what someone did, under their name: the person signed in
// on the request ctx came from, or nobody, for what Pier does on its own.
func (a *API) event(ctx context.Context, project, title, detail, id string) {
	if err := a.Store.RecordEvent(ctx, project, title, detail, id, userFrom(ctx).DisplayName()); err != nil {
		a.Log.Warn("record activity", "err", err)
	}
}
