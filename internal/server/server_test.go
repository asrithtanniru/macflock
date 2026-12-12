package server

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/asrithtanniru/macflock/internal/api"
	"github.com/asrithtanniru/macflock/internal/store"
)

// Every member can read the pool's settings; only the host Mac can change them.
func TestSettingsChangeOnlyFromHost(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := New(st, "tok", log.New(io.Discard, "", 0)).Handler()
	want := api.DefaultSettings()
	want.BatteryFloor = 25
	body, _ := json.Marshal(want)

	put := func(remote string) int {
		r := httptest.NewRequest("PUT", "/settings", bytes.NewReader(body))
		r.Header.Set("X-Pool-Token", "tok")
		r.RemoteAddr = remote
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if code := put("192.168.1.20:51234"); code != http.StatusForbidden {
		t.Fatalf("another Mac changing pool settings: got %d, want 403", code)
	}
	if st.Settings().BatteryFloor == 25 {
		t.Fatal("settings changed despite 403")
	}
	if code := put("127.0.0.1:51234"); code != http.StatusOK {
		t.Fatalf("host changing pool settings: got %d", code)
	}

	r := httptest.NewRequest("GET", "/settings", nil)
	r.Header.Set("X-Pool-Token", "tok")
	r.RemoteAddr = "192.168.1.20:51234"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var got api.Settings
	json.NewDecoder(w.Body).Decode(&got)
	if got != want {
		t.Fatalf("members should read the new settings, got %+v", got)
	}
}
