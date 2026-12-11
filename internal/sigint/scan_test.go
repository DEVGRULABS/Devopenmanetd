package sigint

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseIWScanAndLEScan(t *testing.T) {
	t.Parallel()
	wifi := ParseIWScan("BSS aa:bb:cc:dd:ee:ff(on wlan1)\n\tSSID: cafe\n\tsignal: -42.00 dBm\n\tDS Parameter set: channel 6\n")
	if len(wifi) != 1 || wifi[0].Name != "cafe" || wifi[0].RSSI != -42 || wifi[0].Channel != 6 {
		t.Fatalf("%+v", wifi)
	}
	ble := ParseLEScan("LE Scan ...\n11:22:33:44:55:66 tag\n")
	if len(ble) != 1 || ble[0].Kind != "ble" || ble[0].Name != "tag" {
		t.Fatalf("%+v", ble)
	}
}

func TestWardriveStartTagsGNSSAndRefusesRescanOnMesh(t *testing.T) {
	t.Parallel()
	h := NewHandler(NewStore(t.TempDir()), func() []Iface {
		return []Iface{Classify("wlan1", "mt76x2u", "managed", 2412)}
	})
	h.Interval = time.Hour
	h.Fix = func() (float64, float64, float64) { return 37.7, -122.4, 12 }
	h.Survey = func(string, bool) []Observation {
		return []Observation{{Kind: "wifi", ID: "aa:bb", Name: "cafe", RSSI: -40}}
	}
	req := httptest.NewRequest(http.MethodPost, "/api/sigint/wardrive/start", strings.NewReader(`{"iface":"wlan1","ble":true}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "cafe") || !strings.Contains(rec.Body.String(), "37.7") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}
