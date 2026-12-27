package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"health-dashboard/internal/app"
	"health-dashboard/internal/model"
	"health-dashboard/internal/repo"
)

func New(application *app.App, pin, origin string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/overview", func(w http.ResponseWriter, r *http.Request) {
		ov, err := application.Overview(r.Context())
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, ov)
	})
	addPlan(mux, application)
	addRuns(mux, application)
	mux.HandleFunc("POST /api/sessions", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			DayID string `json:"dayId"`
		}
		if !decode(w, r, &body) {
			return
		}
		sess, err := application.CreateSession(r.Context(), body.DayID)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sess)
	})
	mux.HandleFunc("GET /api/sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		sess, err := application.GetSession(r.Context(), r.PathValue("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sess)
	})
	mux.HandleFunc("POST /api/sessions/{id}/exercises/{exerciseId}/skip", func(w http.ResponseWriter, r *http.Request) {
		sess, err := application.SkipExercise(r.Context(), r.PathValue("id"), r.PathValue("exerciseId"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sess)
	})
	mux.HandleFunc("POST /api/sessions/{id}/exercises/{exerciseId}/stack", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Weights []float64 `json:"weights"`
		}
		if !decode(w, r, &body) {
			return
		}
		sess, err := application.SaveStack(r.Context(), r.PathValue("id"), r.PathValue("exerciseId"), body.Weights)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sess)
	})
	mux.HandleFunc("POST /api/sessions/{id}/exercises/{exerciseId}/swap", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ToID string `json:"toId"`
		}
		if !decode(w, r, &body) {
			return
		}
		sess, err := application.SwapExercise(r.Context(), r.PathValue("id"), r.PathValue("exerciseId"), body.ToID)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sess)
	})
	mux.HandleFunc("POST /api/sessions/{id}/notes", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Notes string `json:"notes"`
		}
		if !decode(w, r, &body) {
			return
		}
		sess, err := application.SetNotes(r.Context(), r.PathValue("id"), body.Notes)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sess)
	})
	mux.HandleFunc("POST /api/sessions/{id}/exercises/{exerciseId}", func(w http.ResponseWriter, r *http.Request) {
		var body model.SaveBody
		if !decode(w, r, &body) {
			return
		}
		sess, err := application.SaveExercise(r.Context(), r.PathValue("id"), r.PathValue("exerciseId"), body)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sess)
	})
	mux.HandleFunc("POST /api/sessions/{id}/rough", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			RoughDay bool `json:"roughDay"`
		}
		if !decode(w, r, &body) {
			return
		}
		sess, err := application.SetRoughDay(r.Context(), r.PathValue("id"), body.RoughDay)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sess)
	})
	mux.HandleFunc("POST /api/sessions/{id}/complete", func(w http.ResponseWriter, r *http.Request) {
		sess, err := application.Complete(r.Context(), r.PathValue("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sess)
	})
	mux.HandleFunc("GET /api/sessions/{id}/debrief", func(w http.ResponseWriter, r *http.Request) {
		result, err := application.Debrief(r.Context(), r.PathValue("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
	key := syncKey(pin, origin)
	addHeart(mux, application, pin, key)
	mux.HandleFunc("DELETE /api/sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := application.Abandon(r.Context(), r.PathValue("id")); err != nil {
			writeErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return withNoStore(withOrigin(origin, withPin(pin, key, mux)))
}

func withNoStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func withOrigin(secret string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if secret != "" && !pinOK(r.Header.Get("X-Origin-Verify"), secret) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Not found."})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func withPin(pin, key string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/health" || syncAllowed(r, key) {
			next.ServeHTTP(w, r)
			return
		}
		if !pinOK(r.Header.Get("X-Site-Pin"), pin) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "That code is not right."})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func pinOK(got, want string) bool {
	if want == "" || len(got) != len(want) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	return decodeUpTo(w, r, dst, 1<<20)
}

func decodeUpTo(w http.ResponseWriter, r *http.Request, dst any, limit int64) bool {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, limit))
	if err := dec.Decode(dst); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "The request body is not valid."})
		return false
	}
	return true
}

func writeErr(w http.ResponseWriter, err error) {
	var active *app.ActiveError
	if errors.As(err, &active) {
		writeJSON(w, http.StatusConflict, map[string]string{
			"error":           "A session is already open.",
			"activeSessionId": active.ID,
		})
		return
	}
	var input *app.InputError
	if errors.As(err, &input) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": input.Msg})
		return
	}
	if errors.Is(err, repo.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Not found."})
		return
	}
	log.Print(err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Something went wrong saving that."})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
