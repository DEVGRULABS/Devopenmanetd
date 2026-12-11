package sigint

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Observation struct {
	Kind      string    `json:"kind"`
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Channel   int       `json:"channel,omitempty"`
	RSSI      int       `json:"rssi"`
	Lat       float64   `json:"lat,omitempty"`
	Lon       float64   `json:"lon,omitempty"`
	AltM      float64   `json:"alt_m,omitempty"`
	FirstSeen time.Time `json:"first_seen"`
	LastSeen  time.Time `json:"last_seen"`
}

type Session struct {
	ID      string        `json:"id"`
	Iface   string        `json:"iface"`
	BLE     bool          `json:"ble"`
	Running bool          `json:"running"`
	Started time.Time     `json:"started"`
	Stopped *time.Time    `json:"stopped,omitempty"`
	Obs     []Observation `json:"observations"`
}

type Store struct {
	mu      sync.Mutex
	dir     string
	now     func() time.Time
	current *Session
	drones  map[string]Drone
	cot     func(Drone)
}

func NewStore(dir string) *Store {
	return &Store{
		dir:    dir,
		now:    time.Now,
		drones: map[string]Drone{},
	}
}

func (s *Store) SetClock(now func() time.Time) {
	if now != nil {
		s.now = now
	}
}

func (s *Store) SetCoT(fn func(Drone)) { s.cot = fn }

func (s *Store) StartWardrive(iface Iface, ble bool) (*Session, error) {
	if err := iface.AllowMonitor(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != nil && s.current.Running {
		return nil, fmt.Errorf("a wardrive session is already running")
	}
	sess := &Session{
		ID:      s.now().UTC().Format("20060102T150405Z"),
		Iface:   iface.Name,
		BLE:     ble,
		Running: true,
		Started: s.now().UTC(),
	}
	s.current = sess
	return cloneSession(sess), nil
}

func (s *Store) Note(kind, id, name string, channel, rssi int, lat, lon, alt float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || !s.current.Running {
		return
	}
	now := s.now().UTC()
	for i := range s.current.Obs {
		if s.current.Obs[i].Kind == kind && s.current.Obs[i].ID == id {
			s.current.Obs[i].LastSeen = now
			s.current.Obs[i].RSSI = rssi
			s.current.Obs[i].Lat = lat
			s.current.Obs[i].Lon = lon
			s.current.Obs[i].AltM = alt
			return
		}
	}
	s.current.Obs = append(s.current.Obs, Observation{
		Kind: kind, ID: id, Name: name, Channel: channel, RSSI: rssi,
		Lat: lat, Lon: lon, AltM: alt, FirstSeen: now, LastSeen: now,
	})
}

func (s *Store) StopWardrive() (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || !s.current.Running {
		return nil, fmt.Errorf("no wardrive session is running")
	}
	now := s.now().UTC()
	s.current.Running = false
	s.current.Stopped = &now
	if err := s.saveLocked(s.current); err != nil {
		return nil, err
	}
	return cloneSession(s.current), nil
}

func (s *Store) Current() *Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil {
		return nil
	}
	return cloneSession(s.current)
}

func (s *Store) ObserveDrone(d Drone) {
	s.mu.Lock()
	if d.LastSeen.IsZero() {
		d.LastSeen = s.now().UTC()
	}
	s.drones[d.ID] = d
	fn := s.cot
	s.mu.Unlock()
	if fn != nil {
		fn(d)
	}
}

func (s *Store) Drones() []Drone {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Drone, 0, len(s.drones))
	for _, d := range s.drones {
		out = append(out, d)
	}
	return out
}

func (s *Store) saveLocked(sess *Session) error {
	if s.dir == "" {
		return nil
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.dir, sess.ID+".json"), raw, 0o644)
}

func WiGLECSV(sess *Session) string {
	var b strings.Builder
	b.WriteString("MAC,SSID,AuthMode,FirstSeen,Channel,RSSI,CurrentLatitude,CurrentLongitude,AltitudeMeters,AccuracyMeters,Type\n")
	if sess == nil {
		return b.String()
	}
	for _, o := range sess.Obs {
		fmt.Fprintf(&b, "%s,%s,%s,%s,%d,%d,%.6f,%.6f,%.1f,,%s\n",
			csv(o.ID), csv(o.Name), "", o.FirstSeen.UTC().Format(time.RFC3339),
			o.Channel, o.RSSI, o.Lat, o.Lon, o.AltM, o.Kind)
	}
	return b.String()
}

func KML(sess *Session) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<kml xmlns="http://www.opengis.net/kml/2.2"><Document><name>DEVGRULABS wardrive</name>`)
	if sess != nil {
		for _, o := range sess.Obs {
			if o.Lat == 0 && o.Lon == 0 {
				continue
			}
			fmt.Fprintf(&b, `<Placemark><name>%s</name><description>%s %s</description><Point><coordinates>%.6f,%.6f,%.1f</coordinates></Point></Placemark>`,
				xml(o.Name), xml(o.Kind), xml(o.ID), o.Lon, o.Lat, o.AltM)
		}
	}
	b.WriteString(`</Document></kml>`)
	return b.String()
}

func cloneSession(in *Session) *Session {
	out := *in
	out.Obs = append([]Observation(nil), in.Obs...)
	return &out
}

func csv(s string) string {
	if strings.ContainsAny(s, ",\"\n") {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

func xml(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(s)
}
