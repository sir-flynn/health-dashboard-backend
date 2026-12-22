package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"health-dashboard/internal/app"
	"health-dashboard/internal/model"
)

const (
	syncPath = "/api/apple-health/sync"
	// maxSync fits four days of readings.
	maxSync = 4 << 20
)

func addHeart(mux *http.ServeMux, application *app.App, pin, key string) {
	mux.HandleFunc("GET /api/apple-health", func(w http.ResponseWriter, r *http.Request) {
		sessions, err := application.HeartSessions(r.Context())
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, model.HeartStatus{Key: key, Sessions: sessions})
	})
	mux.HandleFunc("POST "+syncPath, func(w http.ResponseWriter, r *http.Request) {
		if !pinOK(r.Header.Get("X-Site-Pin"), pin) {
			syncReport(w, r, application)
			return
		}
		var body model.HeartSync
		if !decodeUpTo(w, r, &body, maxSync) {
			return
		}
		result, err := application.SyncHeart(r.Context(), body)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
	mux.HandleFunc("DELETE /api/sessions/{id}/heart", func(w http.ResponseWriter, r *http.Request) {
		sess, err := application.ForgetHeart(r.Context(), r.PathValue("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sess)
	})
	mux.HandleFunc("GET /api/sessions/{id}/heart", func(w http.ResponseWriter, r *http.Request) {
		detail, err := application.HeartDetail(r.Context(), r.PathValue("id"))
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, detail)
	})
}

// syncReport answers the Shortcut in plain words, because it shows the reply as a notification.
func syncReport(w http.ResponseWriter, r *http.Request, application *app.App) {
	defer r.Body.Close()
	say := func(status int, text string) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, text)
	}
	var body struct {
		Report string `json:"report"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxSync)).Decode(&body); err != nil {
		say(http.StatusBadRequest, "Nothing arrived. In Get Contents of URL, set Request Body to JSON and add a Text field called report.")
		return
	}
	message, err := application.SyncReport(r.Context(), body.Report)
	var input *app.InputError
	switch {
	case errors.As(err, &input):
		say(http.StatusBadRequest, input.Msg)
	case err != nil:
		log.Print(err)
		say(http.StatusInternalServerError, "Something went wrong saving that. Run the shortcut again.")
	default:
		say(http.StatusOK, message)
	}
}

// syncKey lets a Shortcut add health readings and nothing else, so it never holds the site code.
// Changing the site code changes it too. The secret keeps the code from being worked out from the key.
func syncKey(pin, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("apple-health-sync:" + pin))
	return hex.EncodeToString(mac.Sum(nil))
}

func syncAllowed(r *http.Request, key string) bool {
	return r.Method == http.MethodPost && r.URL.Path == syncPath && pinOK(r.Header.Get("X-Sync-Key"), key)
}
