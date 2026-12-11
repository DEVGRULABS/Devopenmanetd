package sigint

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPRefusesMeshInterface(t *testing.T) {
	t.Parallel()
	h := NewHandler(NewStore(t.TempDir()), func() []Iface {
		return []Iface{Classify("mesh0", "morse", "mesh point", 915)}
	})
	req := httptest.NewRequest(http.MethodPost, "/api/sigint/wardrive/start", strings.NewReader(`{"iface":"mesh0","ble":true}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "HaLow") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestHTTPObserveDrone(t *testing.T) {
	t.Parallel()
	basic := make([]byte, 25)
	basic[0] = byte(ridBasicID << 4)
	copy(basic[2:], []byte("N-1"))
	body, err := json.Marshal(map[string]any{
		"rssi": -55, "source": "ble", "frames": [][]byte{basic},
	})
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(NewStore(""), func() []Iface { return nil })
	req := httptest.NewRequest(http.MethodPost, "/api/sigint/drones/observe", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "N-1") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}
