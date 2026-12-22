package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSyncKeyOnlyAddsReadings(t *testing.T) {
	h := handler(t)
	key := syncKey("test-pin", "")
	try := func(method, path, header, value string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(`{"report":"HEART DATES 2026-11-14T08:00:00Z\nHEART VALUES 92"}`))
		req.Header.Set(header, value)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	for _, c := range []struct {
		method, path, header, value string
		want                        int
	}{
		{"POST", syncPath, "X-Sync-Key", key, http.StatusOK},
		{"POST", syncPath, "X-Sync-Key", "wrong", http.StatusUnauthorized},
		{"POST", syncPath, "X-Site-Pin", "test-pin", http.StatusOK},
		{"GET", "/api/apple-health", "X-Sync-Key", key, http.StatusUnauthorized},
		{"GET", "/api/overview", "X-Sync-Key", key, http.StatusUnauthorized},
		{"DELETE", "/api/sessions/past-friday/heart", "X-Sync-Key", key, http.StatusUnauthorized},
		{"GET", "/api/sessions/past-friday/heart", "X-Sync-Key", key, http.StatusUnauthorized},
		{"POST", "/api/sessions", "X-Sync-Key", key, http.StatusUnauthorized},
		{"GET", "/api/apple-health", "X-Site-Pin", "test-pin", http.StatusOK},
	} {
		if got := try(c.method, c.path, c.header, c.value); got != c.want {
			t.Errorf("%s %s with %s: %d, want %d", c.method, c.path, c.header, got, c.want)
		}
	}
	if syncKey("test-pin", "a") == syncKey("test-pin", "b") || syncKey("one", "a") == syncKey("two", "a") {
		t.Error("the key has to depend on the secret and the code")
	}
}

func TestSyncKeyOnlyTakesTheReport(t *testing.T) {
	h := handler(t)
	body := `{"workouts":[{"start":"2026-11-06T17:00:00Z","end":"2026-11-06T18:00:00Z","type":"TraditionalStrengthTraining"}]}`
	for header, want := range map[string]string{"X-Sync-Key": "No heart rate readings arrived", "X-Site-Pin": `"matched":1`} {
		req := httptest.NewRequest("POST", syncPath, strings.NewReader(body))
		req.Header.Set(header, map[string]string{"X-Sync-Key": syncKey("test-pin", ""), "X-Site-Pin": "test-pin"}[header])
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s gave %s", header, rec.Body)
		}
	}
}

func TestShortcutIsToldWhatArrived(t *testing.T) {
	h := handler(t)
	for body, want := range map[string]struct {
		status int
		text   string
	}{
		``:                                      {http.StatusBadRequest, "Nothing arrived."},
		`{"report":""}`:                         {http.StatusBadRequest, "No heart rate readings arrived."},
		`{"report":"HEART DATES HEART VALUES"}`: {http.StatusBadRequest, "No heart rate readings arrived."},
		`{"report":"HEART DATES 14 Nov 2026\nHEART VALUES 92"}`:                                                        {http.StatusBadRequest, "ISO 8601"},
		`{"report":"HEART DATES 2026-11-14T08:00:00Z\n2026-11-14T08:00:05Z\nHEART VALUES 92 count/min\n95 count/min"}`: {http.StatusOK, "2 heart rate readings arrived. Nothing new"},
	} {
		req := httptest.NewRequest("POST", syncPath, strings.NewReader(body))
		req.Header.Set("X-Sync-Key", syncKey("test-pin", ""))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want.status || !strings.Contains(rec.Body.String(), want.text) || strings.Contains(rec.Body.String(), "{") {
			t.Errorf("%q gave %d %s", body, rec.Code, rec.Body)
		}
	}
}
