package sigint

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type scriptSource struct {
	mu   sync.Mutex
	sent bool
	pkt  []byte
}

func (s *scriptSource) Read(ctx context.Context) ([]byte, error) {
	s.mu.Lock()
	if !s.sent {
		s.sent = true
		pkt := s.pkt
		s.mu.Unlock()
		return pkt, nil
	}
	s.mu.Unlock()
	<-ctx.Done()
	return nil, ctx.Err()
}

func (s *scriptSource) Close() error { return nil }

func TestCaptureRefusesHaLowAndMesh(t *testing.T) {
	t.Parallel()
	var cmds []string
	h := newCaptureHandler(t, &cmds, nil)
	for _, iface := range []Iface{
		Classify("mesh0", "morse", "mesh point", 915),
		Classify("phy0-ap0", "brcmfmac", "AP", 2437),
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/sigint/drones/start", strings.NewReader(`{"iface":"`+iface.Name+`","channels":"6,149"}`))
		// The handler looks the iface up from List, so the body name must be listed.
		_ = iface
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusOK {
			t.Fatalf("%s was accepted: %s", iface.Name, rec.Body.String())
		}
	}
	if len(cmds) != 0 {
		t.Fatalf("refused radios were commanded: %v", cmds)
	}
}

func TestCaptureDecodesLiveBeacon(t *testing.T) {
	t.Parallel()
	var cmds []string
	basic := make([]byte, 25)
	basic[0] = byte(ridBasicID<<4 | 2)
	copy(basic[2:], []byte("DRONE-9"))
	pack := append([]byte{0xF2, 25, 1}, basic...)
	vendor := append([]byte{0xFA, 0x0B, 0xBC, 0x0D, 1}, pack...)
	ies := ie(0, []byte("field"))
	ies = append(ies, ie(221, vendor)...)
	var beacon []byte
	beacon = append(beacon, 0x80, 0x00, 0, 0)
	beacon = append(beacon, bytesRepeat(0xff, 6)...)
	beacon = append(beacon, []byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0x10}...)
	beacon = append(beacon, []byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0x10}...)
	beacon = append(beacon, 0, 0)
	beacon = append(beacon, make([]byte, 12)...)
	beacon = append(beacon, ies...)
	gate := make(chan struct{})
	h := newCaptureHandler(t, &cmds, nil)
	h.Fix = func() (float64, float64, float64) { return 37.7, -122.4, 8 }
	pkt := append(radiotap(-61, 5745), beacon...)
	h.Cap.open = func(string) (PacketSource, error) {
		return &gateSource{gate: gate, pkt: pkt}, nil
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/sigint/drones/start", strings.NewReader(`{"iface":"wlan1","channels":"6,149"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("drones start %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/sigint/wardrive/start", strings.NewReader(`{"iface":"wlan1","ble":true,"channels":"6,149"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("wardrive %d %s", rec.Code, rec.Body.String())
	}
	close(gate)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && (len(h.Store.Drones()) == 0 || h.Store.Current() == nil || len(h.Store.Current().Obs) == 0) {
		time.Sleep(10 * time.Millisecond)
	}
	drones := h.Store.Drones()
	if len(drones) != 1 || drones[0].ID != "DRONE-9" {
		t.Fatalf("drones %+v", drones)
	}
	sess := h.Store.Current()
	if sess == nil || len(sess.Obs) != 1 || sess.Obs[0].Name != "field" || sess.Obs[0].Lat != 37.7 || sess.Obs[0].Channel != 149 {
		t.Fatalf("session %+v", sess)
	}
	h.Cap.Stop(true, true, false)
	_, _ = h.Store.StopWardrive()
	joined := strings.Join(cmds, "\n")
	if !strings.Contains(joined, "iw dev wlan1 set type monitor") {
		t.Fatalf("monitor was not requested:\n%s", joined)
	}
	if strings.Contains(joined, "mesh0") || strings.Contains(joined, "morse") {
		t.Fatalf("HaLow was touched:\n%s", joined)
	}
}

type gateSource struct {
	gate chan struct{}
	pkt  []byte
	once sync.Once
	sent bool
}

func (s *gateSource) Read(ctx context.Context) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.gate:
	}
	s.once.Do(func() {})
	s.muWait()
	if !s.sent {
		s.sent = true
		return s.pkt, nil
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

func (s *gateSource) muWait() {}

func (s *gateSource) Close() error { return nil }

func newCaptureHandler(t *testing.T, cmds *[]string, pkt []byte) *Handler {
	t.Helper()
	h := NewHandler(NewStore(t.TempDir()), func() []Iface {
		return []Iface{
			Classify("mesh0", "morse", "mesh point", 915),
			Classify("phy0-ap0", "brcmfmac", "AP", 2437),
			Classify("wlan1", "mt76x2u", "managed", 2412),
		}
	})
	var mu sync.Mutex
	h.Cap = NewCapture(h, func(_ context.Context, argv ...string) ([]byte, error) {
		mu.Lock()
		*cmds = append(*cmds, strings.Join(argv, " "))
		mu.Unlock()
		return nil, nil
	}, func(string) (PacketSource, error) {
		return &scriptSource{pkt: pkt}, nil
	}, func(context.Context) (<-chan BLEAdv, string, error) {
		ch := make(chan BLEAdv)
		close(ch)
		return ch, "Bluetooth LE legacy scan", nil
	})
	h.Cap.dwell = time.Hour
	return h
}

func TestWardriveFallsBackToManagedScan(t *testing.T) {
	t.Parallel()
	h := NewHandler(NewStore(t.TempDir()), func() []Iface {
		return []Iface{Classify("wlan0", "brcmfmac", "managed", 2437)}
	})
	h.Survey = func(string, bool) []Observation {
		return []Observation{{Kind: "wifi", ID: "aa:bb", Name: "fallback"}}
	}
	h.Cap = NewCapture(h, func(context.Context, ...string) ([]byte, error) {
		return nil, context.DeadlineExceeded
	}, func(string) (PacketSource, error) {
		t.Fatal("socket opened without monitor mode")
		return nil, nil
	}, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/sigint/wardrive/start", strings.NewReader(`{"iface":"wlan0","channels":"6"}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "fallback") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func bytesRepeat(b byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = b
	}
	return out
}
