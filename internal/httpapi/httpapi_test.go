package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"health-dashboard/internal/app"
	"health-dashboard/internal/model"
	"health-dashboard/internal/repo"
)

func handler(t *testing.T) http.Handler {
	t.Helper()
	mem := repo.NewMemory()
	if err := app.Seed(context.Background(), mem); err != nil {
		t.Fatal(err)
	}
	past := model.Session{ID: "past-friday", DayID: "monday", Date: "2026-11-06", Status: "complete", CompletedAt: "2026-11-06T18:00:00Z"}
	if err := mem.SaveSession(context.Background(), past); err != nil {
		t.Fatal(err)
	}
	return New(app.New(mem, time.UTC), "test-pin", "")
}

func TestOriginSecret(t *testing.T) {
	mem := repo.NewMemory()
	h := New(app.New(mem, time.UTC), "test-pin", "origin-secret")
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing origin %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req.Header.Set("X-Origin-Verify", "origin-secret")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health %d", rec.Code)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("cache %q", rec.Header().Get("Cache-Control"))
	}
}

func TestPinRequired(t *testing.T) {
	h := handler(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/overview", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/health", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health %d", rec.Code)
	}
}

func TestNewRoutesNeedThePin(t *testing.T) {
	h := handler(t)
	for _, path := range []string{"/api/sessions/x/notes", "/api/sessions/x/exercises/low-row/swap"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(`{}`)))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s answered %d without the pin", path, rec.Code)
		}
	}
}

func TestCreateAndSave(t *testing.T) {
	h := handler(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/sessions", bytes.NewBufferString(`{"dayId":"wednesday"}`))
	req.Header.Set("X-Site-Pin", "test-pin")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var sess struct {
		ID    string `json:"id"`
		Queue []struct {
			ExerciseID string `json:"exerciseId"`
			Warmups    []any  `json:"warmups"`
		} `json:"queue"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &sess); err != nil {
		t.Fatal(err)
	}
	if sess.Queue[0].ExerciseID != "incline-press" || len(sess.Queue[0].Warmups) != 2 {
		t.Fatalf("first exercise %+v", sess.Queue[0])
	}
	rec = httptest.NewRecorder()
	body := `{"effort":"solid","warmups":[{"weightKg":20,"reps":10},{"weightKg":35,"reps":5}],"sets":[{"weightKg":50,"reps":8},{"weightKg":50,"reps":8},{"weightKg":50,"reps":8}]}`
	req = httptest.NewRequest(http.MethodPost, "/api/sessions/"+sess.ID+"/exercises/incline-press", bytes.NewBufferString(body))
	req.Header.Set("X-Site-Pin", "test-pin")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("save %d %s", rec.Code, rec.Body.String())
	}
}
