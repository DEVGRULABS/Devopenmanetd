package sigint

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCameraSignatures(t *testing.T) {
	t.Parallel()
	if !strings.Contains(strings.Join(cameraSignatures.sources, " "), "flock-you") {
		t.Fatal("signature sources were not loaded")
	}
	high := frameWithSSID(0x80, "Flock-AB12CD", "b4:1e:52:00:00:01")
	hit, ok := MatchWifiFrame(high)
	if !ok || hit.Confidence != "high" || hit.Alert == "" {
		t.Fatalf("ssid %+v ok=%v", hit, ok)
	}
	probe := frameWithSSID(0x40, "", "70:c9:4e:11:22:33")
	hit, ok = MatchWifiFrame(probe)
	if !ok || hit.Confidence != "medium" {
		t.Fatalf("probe %+v ok=%v", hit, ok)
	}
	plain := frameWithSSID(0x80, "home", "aa:bb:cc:00:00:01")
	if _, ok := MatchWifiFrame(plain); ok {
		t.Fatal("unrelated beacon matched")
	}
	adv := BLEAdv{Addr: "11:22:33:44:55:66", RSSI: -40, Data: []byte{0x0d, 0x09, 'P', 'e', 'n', 'g', 'u', 'i', 'n', '-', '1', '2', '3', '4', '5', '6', '7', '8', '9', '0'}}
	// length 13 = type + 12 name bytes? Penguin-1234567890 is 18 chars. Rebuild.
	name := []byte("Penguin-1234567890")
	adv.Data = append([]byte{byte(1 + len(name)), 0x09}, name...)
	hit, ok = MatchBLE(adv)
	if !ok || hit.Confidence != "medium" || hit.Kind != "ble" {
		t.Fatalf("ble %+v ok=%v", hit, ok)
	}
}

func TestCameraWatchRefusesMesh(t *testing.T) {
	t.Parallel()
	var cmds []string
	h := newCaptureHandler(t, &cmds, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/sigint/cameras/start", strings.NewReader(`{"iface":"mesh0","channels":"6,149"}`)))
	if rec.Code == http.StatusOK || len(cmds) != 0 {
		t.Fatalf("%d %s cmds=%v", rec.Code, rec.Body.String(), cmds)
	}
	raw := `{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[-122.4,37.7]},"properties":{"name":"known","surveillance":"ALPR"}}]}`
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/sigint/cameras/sites", strings.NewReader(raw)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "known") {
		t.Fatalf("sites %d %s", rec.Code, rec.Body.String())
	}
}

func frameWithSSID(subtypeByte byte, ssid, addr string) RadioFrame {
	parts := strings.Split(addr, ":")
	var macb [6]byte
	for i := 0; i < 6 && i < len(parts); i++ {
		var v int
		_, _ = fmtSscanf(parts[i], &v)
		macb[i] = byte(v)
	}
	body := []byte{subtypeByte, 0, 0, 0}
	body = append(body, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}...)
	body = append(body, macb[:]...)
	body = append(body, macb[:]...)
	body = append(body, 0, 0)
	if subtypeByte == 0x80 {
		body = append(body, make([]byte, 12)...)
	}
	body = append(body, ie(0, []byte(ssid))...)
	return RadioFrame{Payload: body, RSSI: -50, Channel: 6}
}

func fmtSscanf(s string, v *int) (int, error) {
	n := 0
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
			n = n*16 + int(c-'0')
		case c >= 'a' && c <= 'f':
			n = n*16 + int(c-'a'+10)
		case c >= 'A' && c <= 'F':
			n = n*16 + int(c-'A'+10)
		}
	}
	*v = n
	return 1, nil
}
