package httpapi

import (
	"net/http"

	"health-dashboard/internal/app"
	"health-dashboard/internal/model"
)

// addPlan has everything that changes the plan itself.
func addPlan(mux *http.ServeMux, application *app.App) {
	mux.HandleFunc("POST /api/setup", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			model.Setup
			From []string `json:"from"`
		}
		if !decode(w, r, &body) {
			return
		}
		plan, err := application.SaveSetup(r.Context(), body.Setup, body.From)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, plan)
	})
	mux.HandleFunc("POST /api/days", func(w http.ResponseWriter, r *http.Request) {
		var body model.Workout
		if !decode(w, r, &body) {
			return
		}
		plan, err := application.AddDay(r.Context(), body)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, plan)
	})
	mux.HandleFunc("POST /api/days/{id}", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			From model.Workout `json:"from"`
			To   model.Workout `json:"to"`
		}
		if !decode(w, r, &body) {
			return
		}
		plan, err := application.SaveDay(r.Context(), r.PathValue("id"), body.From, body.To)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, plan)
	})
	mux.HandleFunc("POST /api/days/{id}/remove", func(w http.ResponseWriter, r *http.Request) {
		var body model.Workout
		if !decode(w, r, &body) {
			return
		}
		plan, err := application.RemoveDay(r.Context(), r.PathValue("id"), body)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, plan)
	})
	mux.HandleFunc("POST /api/lifts", func(w http.ResponseWriter, r *http.Request) {
		var body model.NewLift
		if !decode(w, r, &body) {
			return
		}
		plan, err := application.AddLift(r.Context(), body)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, plan)
	})
	mux.HandleFunc("POST /api/lifts/{id}", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		if !decode(w, r, &body) {
			return
		}
		plan, err := application.RenameLift(r.Context(), r.PathValue("id"), body.Name)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, plan)
	})
	mux.HandleFunc("DELETE /api/lifts/{id}", func(w http.ResponseWriter, r *http.Request) {
		plan, err := application.RemoveLift(r.Context(), r.PathValue("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, plan)
	})
}
