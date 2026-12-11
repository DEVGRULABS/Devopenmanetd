package sdr

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHTTPStartStop(t *testing.T) {
	t.Parallel()
	arb := New(Config{
		Probe:   func(context.Context) (bool, string) { return true, "rtl-sdr" },
		Command: holdCommand(),
		Now:     func() time.Time { return time.Unix(1, 0).UTC() },
	})
	h := NewHandler(arb)
	start := httptest.NewRequest(http.MethodPost, "/api/sdr/start", strings.NewReader(`{"mode":"adsb"}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, start)
	if rec.Code != http.StatusOK {
		t.Fatalf("start %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"adsb_port":8090`) {
		t.Fatalf("body %s", rec.Body.String())
	}

	busy := httptest.NewRequest(http.MethodPost, "/api/sdr/start", strings.NewReader(`{"mode":"ais"}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, busy)
	if rec.Code != http.StatusConflict {
		t.Fatalf("busy %d %s", rec.Code, rec.Body.String())
	}

	stop := httptest.NewRequest(http.MethodPost, "/api/sdr/stop", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, stop)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"mode":"idle"`) {
		t.Fatalf("stop %d %s", rec.Code, rec.Body.String())
	}
}

func TestHTTPRejectsBadJSON(t *testing.T) {
	t.Parallel()
	h := NewHandler(New(Config{
		Probe: func(context.Context) (bool, string) { return true, "rtl" },
		Command: func(context.Context, ...string) (io.ReadCloser, io.ReadCloser, func() error, error) {
			return nil, nil, nil, nil
		},
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/sdr/start", strings.NewReader(`{`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code %d", rec.Code)
	}
}
