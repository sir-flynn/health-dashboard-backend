package httpapi

import (
	"net/http"
	"strconv"

	"health-dashboard/internal/app"
	"health-dashboard/internal/model"
)

func addRuns(mux *http.ServeMux, application *app.App) {
	mux.HandleFunc("GET /api/runs", func(w http.ResponseWriter, r *http.Request) {
		runs, err := application.Runs(r.Context())
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, runs)
	})
	mux.HandleFunc("POST /api/runs", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Runs []model.ExportedRun `json:"runs"`
		}
		if !decode(w, r, &body) {
			return
		}
		saved, err := application.SaveRuns(r.Context(), body.Runs)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"saved": saved})
	})
	mux.HandleFunc("DELETE /api/runs/{start}", func(w http.ResponseWriter, r *http.Request) {
		start, _ := strconv.ParseInt(r.PathValue("start"), 10, 64) // No run starts at 0.
		if err := application.RemoveRun(r.Context(), start); err != nil {
			writeErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
