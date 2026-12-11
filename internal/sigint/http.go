package sigint

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

type Handler struct {
	Store    *Store
	List     func() []Iface
	Survey   func(iface string, ble bool) []Observation
	Fix      func() (lat, lon, alt float64)
	Interval time.Duration
	Cap      *Capture
}

func NewHandler(store *Store, list func() []Iface) *Handler {
	if list == nil {
		list = func() []Iface { return nil }
	}
	return &Handler{Store: store, List: list}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/sigint/ifaces":
		writeJSON(w, http.StatusOK, map[string]any{"ifaces": h.List()})
	case r.Method == http.MethodGet && r.URL.Path == "/api/sigint/capture":
		writeJSON(w, http.StatusOK, h.captureStatus())
	case r.Method == http.MethodGet && r.URL.Path == "/api/sigint/drones":
		writeJSON(w, http.StatusOK, map[string]any{"drones": h.Store.Drones()})
	case r.Method == http.MethodPost && r.URL.Path == "/api/sigint/drones/start":
		h.startDrones(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/sigint/drones/stop":
		if h.Cap != nil {
			h.Cap.Stop(true, false)
		}
		writeJSON(w, http.StatusOK, h.captureStatus())
	case r.Method == http.MethodPost && r.URL.Path == "/api/sigint/drones/observe":
		var body struct {
			Frames [][]byte `json:"frames"`
			RSSI   int      `json:"rssi"`
			Source string   `json:"source"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
		drone, ok := ParseRIDMessages(body.Frames, body.RSSI, body.Source, h.Store.now())
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no remote id"})
			return
		}
		h.Store.ObserveDrone(drone)
		writeJSON(w, http.StatusOK, drone)
	case r.Method == http.MethodGet && r.URL.Path == "/api/sigint/wardrive":
		writeJSON(w, http.StatusOK, map[string]any{"session": h.Store.Current()})
	case r.Method == http.MethodPost && r.URL.Path == "/api/sigint/wardrive/start":
		var body struct {
			Iface    string `json:"iface"`
			BLE      bool   `json:"ble"`
			Channels string `json:"channels"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
		iface, ok := h.find(body.Iface)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown interface"})
			return
		}
		if _, err := h.Store.StartWardrive(iface, body.BLE); err != nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		if h.Cap != nil {
			err := h.Cap.Start(iface, false, true, body.BLE, ParseChannelList(body.Channels))
			if errors.Is(err, ErrFallback) {
				h.ingest(iface.Name, body.BLE)
				if h.Survey != nil {
					go h.rescan(iface.Name, body.BLE)
				}
			} else if err != nil {
				_, _ = h.Store.StopWardrive()
				writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
				return
			}
		} else {
			h.ingest(iface.Name, body.BLE)
			if h.Survey != nil {
				go h.rescan(iface.Name, body.BLE)
			}
		}
		writeJSON(w, http.StatusOK, h.Store.Current())
	case r.Method == http.MethodPost && r.URL.Path == "/api/sigint/wardrive/stop":
		sess, err := h.Store.StopWardrive()
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		if h.Cap != nil {
			h.Cap.Stop(false, true)
		}
		writeJSON(w, http.StatusOK, sess)
	case r.Method == http.MethodGet && r.URL.Path == "/api/sigint/wardrive/export":
		sess := h.Store.Current()
		switch r.URL.Query().Get("format") {
		case "kml":
			w.Header().Set("Content-Type", "application/vnd.google-earth.kml+xml")
			_, _ = w.Write([]byte(KML(sess)))
		default:
			w.Header().Set("Content-Type", "text/csv")
			_, _ = w.Write([]byte(WiGLECSV(sess)))
		}
	default:
		http.NotFound(w, r)
	}
}

func (h *Handler) ingest(iface string, ble bool) {
	if h.Survey == nil {
		return
	}
	lat, lon, alt := 0.0, 0.0, 0.0
	if h.Fix != nil {
		lat, lon, alt = h.Fix()
	}
	for _, obs := range h.Survey(iface, ble) {
		if obs.Lat == 0 && obs.Lon == 0 {
			obs.Lat, obs.Lon, obs.AltM = lat, lon, alt
		}
		h.Store.Note(obs.Kind, obs.ID, obs.Name, obs.Channel, obs.RSSI, obs.Lat, obs.Lon, obs.AltM)
	}
}

func (h *Handler) rescan(iface string, ble bool) {
	interval := h.Interval
	if interval <= 0 {
		interval = 15 * time.Second
	}
	for {
		time.Sleep(interval)
		if h.Cap != nil && h.Cap.Monitoring() {
			return
		}
		cur := h.Store.Current()
		if cur == nil || !cur.Running {
			return
		}
		h.ingest(iface, ble)
	}
}

func (h *Handler) startDrones(w http.ResponseWriter, r *http.Request) {
	if h.Cap == nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "capture is not available"})
		return
	}
	var body struct {
		Iface    string `json:"iface"`
		Channels string `json:"channels"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	iface, ok := h.find(body.Iface)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown interface"})
		return
	}
	if err := h.Cap.Start(iface, true, false, true, ParseChannelList(body.Channels)); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, h.captureStatus())
}

func (h *Handler) captureStatus() Status {
	ifaces := h.List()
	if h.Cap == nil {
		st := Status{Detail: "No USB adapter attached. Plug in an MT7612U, MT7921AU, or RTL8812AU. The HaLow mesh is not used."}
		for _, iface := range ifaces {
			if iface.USB && iface.MonitorOK {
				st.AdapterPresent = true
				st.Detail = ""
			}
		}
		return st
	}
	return h.Cap.Status(ifaces)
}

func (h *Handler) find(name string) (Iface, bool) {
	for _, iface := range h.List() {
		if iface.Name == name {
			return iface, true
		}
	}
	return Iface{}, false
}

func writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(body)
}
