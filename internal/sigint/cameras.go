package sigint

import (
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Camera signatures are passive and receive-only. They are copied from
// public research and can be replaced by editing flock_signatures.json.
// Sources: colonelpanichacks/flock-you, nitekry/nite-oui-collection,
// DeflockJoplin/flock-you, and nsm-barii/dooku. This matcher never
// transmits and never connects to a camera.

//go:embed flock_signatures.json
var flockSignaturesJSON []byte

type signatureFile struct {
	Sources        []string `json:"sources"`
	SSIDExactHigh  []string `json:"ssid_exact_high"`
	SSIDPrefixHigh []string `json:"ssid_prefix_high"`
	OUIHigh        []string `json:"oui_high"`
	OUICommunity   []string `json:"oui_community"`
	BLENameExact   []string `json:"ble_name_exact"`
	BLENameRegexp  []string `json:"ble_name_regexp"`
	BLECompanyIDs  []int    `json:"ble_company_ids"`
}

type signatures struct {
	sources      []string
	ssidExact    map[string]bool
	ssidPrefix   []string
	ouiHigh      map[string]bool
	ouiCommunity map[string]bool
	bleExact     map[string]bool
	bleRegexp    []*regexp.Regexp
	bleCompany   map[int]bool
}

var cameraSignatures = loadSignatures()

func loadSignatures() signatures {
	var file signatureFile
	_ = json.Unmarshal(flockSignaturesJSON, &file)
	out := signatures{
		sources:      file.Sources,
		ssidExact:    map[string]bool{},
		ouiHigh:      map[string]bool{},
		ouiCommunity: map[string]bool{},
		bleExact:     map[string]bool{},
		bleCompany:   map[int]bool{},
	}
	for _, s := range file.SSIDExactHigh {
		out.ssidExact[strings.ToLower(s)] = true
	}
	for _, s := range file.SSIDPrefixHigh {
		out.ssidPrefix = append(out.ssidPrefix, strings.ToLower(s))
	}
	for _, s := range file.OUIHigh {
		out.ouiHigh[strings.ToLower(s)] = true
	}
	for _, s := range file.OUICommunity {
		out.ouiCommunity[strings.ToLower(s)] = true
	}
	for _, s := range file.BLENameExact {
		out.bleExact[strings.ToLower(s)] = true
	}
	for _, s := range file.BLENameRegexp {
		if re, err := regexp.Compile(s); err == nil {
			out.bleRegexp = append(out.bleRegexp, re)
		}
	}
	for _, id := range file.BLECompanyIDs {
		out.bleCompany[id] = true
	}
	return out
}

// CameraHit is one passive ALPR-signature detection.
type CameraHit struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	Name       string    `json:"name"`
	Confidence string    `json:"confidence"`
	Reason     string    `json:"reason"`
	RSSI       int       `json:"rssi"`
	Lat        float64   `json:"lat,omitempty"`
	Lon        float64   `json:"lon,omitempty"`
	AltM       float64   `json:"alt_m,omitempty"`
	LastSeen   time.Time `json:"last_seen"`
	Alert      string    `json:"alert,omitempty"`
}

// CameraSite is an imported offline map point. Nothing is fetched for it.
type CameraSite struct {
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
	Note string  `json:"note,omitempty"`
}

func MatchWifiFrame(frame RadioFrame) (CameraHit, bool) {
	body := frame.Payload
	if len(body) < 24 {
		return CameraHit{}, false
	}
	fc := binary.LittleEndian.Uint16(body[0:2])
	if fc&0x000c != 0 {
		return CameraHit{}, false
	}
	subtype := int((fc >> 4) & 0xF)
	addr := mac(body[10:16])
	oui := ouiOf(addr)
	var ssid string
	wildcard := false
	switch subtype {
	case mgmtProbe:
		ssid, wildcard = ssidIE(body[24:])
	case mgmtBeacon, mgmtProbeR:
		if len(body) >= 36 {
			ssid, _ = ssidIE(body[36:])
		}
	default:
		return CameraHit{}, false
	}
	conf, reason, ok := cameraSignatures.classifyWifi(ssid, oui, subtype == mgmtProbe && wildcard)
	if !ok {
		return CameraHit{}, false
	}
	name := ssid
	if name == "" {
		name = "(no ssid)"
	}
	return CameraHit{
		ID: addr, Kind: "wifi", Name: name, Confidence: conf, Reason: reason, RSSI: frame.RSSI,
		Alert: cameraAlert(conf),
	}, true
}

func MatchBLE(adv BLEAdv) (CameraHit, bool) {
	name := bleLocalName(adv.Data)
	company := bleCompanyID(adv.Data)
	conf, reason, ok := cameraSignatures.classifyBLE(name, company)
	if !ok {
		return CameraHit{}, false
	}
	if name == "" {
		name = reason
	}
	return CameraHit{
		ID: adv.Addr, Kind: "ble", Name: name, Confidence: conf, Reason: reason, RSSI: adv.RSSI,
		Alert: cameraAlert(conf),
	}, true
}

func (s signatures) classifyWifi(ssid, oui string, wildcardProbe bool) (string, string, bool) {
	key := strings.ToLower(strings.TrimSpace(ssid))
	if key != "" && (s.ssidExact[key] || hasPrefix(s.ssidPrefix, key)) {
		return "high", "SSID " + ssid, true
	}
	if s.ouiHigh[oui] {
		if wildcardProbe {
			return "high", "Flock OUI wildcard probe", true
		}
		return "high", "Flock Safety OUI", true
	}
	if s.ouiCommunity[oui] && wildcardProbe {
		return "medium", "community OUI wildcard probe", true
	}
	if s.ouiCommunity[oui] {
		return "low", "community OUI", true
	}
	return "", "", false
}

func (s signatures) classifyBLE(name string, company int) (string, string, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	if key != "" && (s.ssidExact[key] || hasPrefix(s.ssidPrefix, key) || s.bleExact[key]) {
		return "medium", "BLE name " + name, true
	}
	for _, re := range s.bleRegexp {
		if re.MatchString(key) {
			return "medium", "BLE name " + name, true
		}
	}
	if s.bleCompany[company] {
		return "medium", "BLE company 0x09C8", true
	}
	return "", "", false
}

func cameraAlert(conf string) string {
	if conf == "high" || conf == "medium" {
		return "ALPR signature"
	}
	return ""
}

func ssidIE(ies []byte) (string, bool) {
	for len(ies) >= 2 {
		id := ies[0]
		n := int(ies[1])
		if len(ies) < 2+n {
			break
		}
		if id == 0 {
			return strings.TrimRight(string(ies[2:2+n]), "\x00"), n == 0
		}
		ies = ies[2+n:]
	}
	return "", false
}

type adField struct {
	typ byte
	val []byte
}

func bleLocalName(data []byte) string {
	for _, field := range adFields(data) {
		if field.typ == 0x09 || field.typ == 0x08 {
			return string(field.val)
		}
	}
	return ""
}

func bleCompanyID(data []byte) int {
	for _, field := range adFields(data) {
		if field.typ == 0xFF && len(field.val) >= 2 {
			return int(field.val[0]) | int(field.val[1])<<8
		}
	}
	return 0
}

func adFields(data []byte) []adField {
	var out []adField
	for len(data) >= 2 {
		n := int(data[0])
		if n == 0 || len(data) < 1+n {
			break
		}
		out = append(out, adField{typ: data[1], val: append([]byte(nil), data[2:1+n]...)})
		data = data[1+n:]
	}
	return out
}

func ouiOf(addr string) string {
	if len(addr) < 8 {
		return ""
	}
	return strings.ToLower(addr[:8])
}

func hasPrefix(prefixes []string, value string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(value, p) {
			return true
		}
	}
	return false
}

func CameraCSV(hits []CameraHit) string {
	var b strings.Builder
	b.WriteString("time,confidence,kind,id,name,reason,rssi,lat,lon,alt_m,alert\n")
	for _, hit := range hits {
		fmt.Fprintf(&b, "%s,%s,%s,%s,%s,%s,%d,%.6f,%.6f,%.1f,%s\n",
			hit.LastSeen.UTC().Format(time.RFC3339), csv(hit.Confidence), csv(hit.Kind),
			csv(hit.ID), csv(hit.Name), csv(hit.Reason), hit.RSSI, hit.Lat, hit.Lon, hit.AltM, csv(hit.Alert))
	}
	return b.String()
}

func CameraKML(hits []CameraHit, sites []CameraSite) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<kml xmlns="http://www.opengis.net/kml/2.2"><Document><name>DEVGRULABS cameras</name>`)
	for _, hit := range hits {
		if hit.Lat == 0 && hit.Lon == 0 {
			continue
		}
		fmt.Fprintf(&b, `<Placemark><name>%s</name><description>%s %s %s</description><Point><coordinates>%.6f,%.6f,%.1f</coordinates></Point></Placemark>`,
			xml(hit.Name), xml(hit.Confidence), xml(hit.Kind), xml(hit.ID), hit.Lon, hit.Lat, hit.AltM)
	}
	for _, site := range sites {
		fmt.Fprintf(&b, `<Placemark><name>%s</name><description>imported %s</description><Point><coordinates>%.6f,%.6f,0</coordinates></Point></Placemark>`,
			xml(site.Name), xml(site.Note), site.Lon, site.Lat)
	}
	b.WriteString(`</Document></kml>`)
	return b.String()
}

func (s *Store) ObserveCamera(hit CameraHit) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cameras == nil {
		s.cameras = map[string]CameraHit{}
	}
	if hit.LastSeen.IsZero() {
		hit.LastSeen = s.now().UTC()
	}
	if prev, ok := s.cameras[hit.ID]; ok && hit.Lat == 0 && hit.Lon == 0 {
		hit.Lat, hit.Lon, hit.AltM = prev.Lat, prev.Lon, prev.AltM
	}
	s.cameras[hit.ID] = hit
}

func (s *Store) Cameras() []CameraHit {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]CameraHit, 0, len(s.cameras))
	for _, hit := range s.cameras {
		out = append(out, hit)
	}
	return out
}

func (s *Store) ReplaceSites(sites []CameraSite) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sites = append([]CameraSite(nil), sites...)
}

func (s *Store) Sites() []CameraSite {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]CameraSite(nil), s.sites...)
}

// ParseSites reads a GeoJSON FeatureCollection of points. Coordinates are
// longitude, latitude. The file is whatever the operator imported.
func ParseSites(raw []byte) ([]CameraSite, error) {
	var doc struct {
		Type     string `json:"type"`
		Features []struct {
			Geometry struct {
				Type        string    `json:"type"`
				Coordinates []float64 `json:"coordinates"`
			} `json:"geometry"`
			Properties map[string]any `json:"properties"`
		} `json:"features"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	var sites []CameraSite
	for _, feature := range doc.Features {
		if len(feature.Geometry.Coordinates) < 2 {
			continue
		}
		name, _ := feature.Properties["name"].(string)
		if name == "" {
			name, _ = feature.Properties["operator"].(string)
		}
		if name == "" {
			name = "camera"
		}
		note, _ := feature.Properties["surveillance"].(string)
		sites = append(sites, CameraSite{
			Name: name,
			Lon:  feature.Geometry.Coordinates[0],
			Lat:  feature.Geometry.Coordinates[1],
			Note: note,
		})
	}
	return sites, nil
}
