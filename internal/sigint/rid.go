package sigint

import (
	"encoding/binary"
	"math"
	"strings"
	"time"
)

// OpenDroneID / ASTM F3411 basic message is 25 bytes.
// Byte 0 high nibble is the message type and the low nibble is the
// protocol version, matching the OpenDroneID reference codec.
const ridMessageLen = 25

const (
	ridBasicID  = 0
	ridLocation = 1
	ridSystem   = 4
)

type Drone struct {
	ID          string    `json:"id"`
	Lat         float64   `json:"lat,omitempty"`
	Lon         float64   `json:"lon,omitempty"`
	OperatorLat float64   `json:"operator_lat,omitempty"`
	OperatorLon float64   `json:"operator_lon,omitempty"`
	AltM        float64   `json:"alt_m,omitempty"`
	SpeedMps    float64   `json:"speed_mps,omitempty"`
	RSSI        int       `json:"rssi"`
	Source      string    `json:"source"`
	LastSeen    time.Time `json:"last_seen"`
	Alert       string    `json:"alert,omitempty"`
}

// ParseRIDMessages folds one or more 25-byte OpenDroneID messages into
// a drone observation. rssi is the capture RSSI. source is "wifi" or "ble".
func ParseRIDMessages(frames [][]byte, rssi int, source string, now time.Time) (Drone, bool) {
	var d Drone
	d.RSSI = rssi
	d.Source = source
	d.LastSeen = now
	seen := false
	for _, frame := range frames {
		if len(frame) < ridMessageLen {
			continue
		}
		msgType := int(frame[0] >> 4)
		switch msgType {
		case ridBasicID:
			id := strings.TrimRight(string(frame[2:22]), "\x00 ")
			if id != "" {
				d.ID = id
				seen = true
			}
		case ridLocation:
			d.Lat = int32ToDeg(binary.LittleEndian.Uint32(frame[5:9]))
			d.Lon = int32ToDeg(binary.LittleEndian.Uint32(frame[9:13]))
			d.SpeedMps = float64(frame[3]) * 0.25
			rawAlt := binary.LittleEndian.Uint16(frame[13:15])
			d.AltM = float64(rawAlt)*0.5 - 1000
			seen = true
		case ridSystem:
			d.OperatorLat = int32ToDeg(binary.LittleEndian.Uint32(frame[3:7]))
			d.OperatorLon = int32ToDeg(binary.LittleEndian.Uint32(frame[7:11]))
			seen = true
		}
	}
	if !seen || d.ID == "" {
		return Drone{}, false
	}
	if d.OperatorLat == 0 && d.OperatorLon == 0 {
		d.Alert = "remote ID without an operator location"
	}
	return d, true
}

func int32ToDeg(v uint32) float64 {
	deg := float64(int32(v)) / 1e7
	if math.Abs(deg) > 180 {
		return 0
	}
	return deg
}
