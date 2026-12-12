package sigint

import (
	"encoding/binary"
	"fmt"
	"strings"
)

const (
	mgmtBeacon = 8
	mgmtProbe  = 4
	mgmtProbeR = 5
	mgmtAction = 13
)

var (
	odidOUI = []byte{0xFA, 0x0B, 0xBC}
	nanOUI  = []byte{0x50, 0x6F, 0x9A}
	nanSID  = []byte{0x88, 0x69, 0x19, 0x9D, 0x92, 0x09}
)

// WifiHit is what one management frame contributes to the survey.
type WifiHit struct {
	Observations []Observation
	RID          [][]byte
}

// DecodeWifi parses a beacon, probe request, probe response, or NAN
// action frame. Remote ID rides in the ASTM vendor IE or the NAN
// service descriptor.
func DecodeWifi(frame RadioFrame) WifiHit {
	body := frame.Payload
	if len(body) < 24 {
		return WifiHit{}
	}
	fc := binary.LittleEndian.Uint16(body[0:2])
	if fc&0x000c != 0 { // not a management frame
		return WifiHit{}
	}
	subtype := int((fc >> 4) & 0xF)
	bssid := mac(body[16:22])
	src := mac(body[10:16])
	var hit WifiHit
	switch subtype {
	case mgmtBeacon, mgmtProbeR:
		hit = decodeBeacon(body[24:], bssid, frame)
	case mgmtProbe:
		hit = decodeProbeReq(body[24:], src, frame)
	case mgmtAction:
		hit.RID = decodeNAN(body)
	}
	return hit
}

func decodeBeacon(fixed []byte, bssid string, frame RadioFrame) WifiHit {
	if len(fixed) < 12 {
		return WifiHit{}
	}
	cap := binary.LittleEndian.Uint16(fixed[10:12])
	ssid, channel, enc, rid := walkIEs(fixed[12:], cap)
	obs := Observation{
		Kind: "wifi", ID: bssid, Name: ssid, Channel: channel,
		RSSI: frame.RSSI, Encryption: enc,
	}
	if obs.Channel == 0 {
		obs.Channel = frame.Channel
	}
	return WifiHit{Observations: []Observation{obs}, RID: rid}
}

func decodeProbeReq(ies []byte, client string, frame RadioFrame) WifiHit {
	ssid, channel, _, _ := walkIEs(ies, 0)
	if ssid == "" {
		ssid = "(broadcast)"
	}
	obs := Observation{
		Kind: "client", ID: client, Name: ssid, Channel: channel, RSSI: frame.RSSI,
	}
	if obs.Channel == 0 {
		obs.Channel = frame.Channel
	}
	return WifiHit{Observations: []Observation{obs}}
}

func walkIEs(ies []byte, capability uint16) (ssid string, channel int, enc string, rid [][]byte) {
	privacy := capability&0x0010 != 0
	hasRSN := false
	hasWPA := false
	for len(ies) >= 2 {
		id := ies[0]
		n := int(ies[1])
		if len(ies) < 2+n {
			break
		}
		val := ies[2 : 2+n]
		ies = ies[2+n:]
		switch id {
		case 0:
			ssid = strings.TrimRight(string(val), "\x00")
		case 3:
			if len(val) >= 1 {
				channel = int(val[0])
			}
		case 48:
			hasRSN = true
		case 221:
			if isWPA(val) {
				hasWPA = true
			}
			if msgs := odidFromVendor(val); len(msgs) > 0 {
				rid = append(rid, msgs...)
			}
		}
	}
	switch {
	case hasRSN:
		enc = "WPA2"
	case hasWPA:
		enc = "WPA"
	case privacy:
		enc = "WEP"
	default:
		enc = "Open"
	}
	return ssid, channel, enc, rid
}

func isWPA(val []byte) bool {
	return len(val) >= 4 && val[0] == 0x00 && val[1] == 0x50 && val[2] == 0xF2 && val[3] == 0x01
}

func odidFromVendor(val []byte) [][]byte {
	if len(val) < 6 || !bytesEqual(val[:3], odidOUI) || val[3] != 0x0D {
		return nil
	}
	// OUI, type, message counter, then a message pack or raw messages.
	return splitODID(val[5:])
}

func decodeNAN(frame []byte) [][]byte {
	if len(frame) < 24+6 {
		return nil
	}
	body := frame[24:]
	if body[0] != 0x04 || body[1] != 0x09 || !bytesEqual(body[2:5], nanOUI) || body[5] != 0x13 {
		return nil
	}
	attr := body[6:]
	for len(attr) >= 3 {
		id := attr[0]
		n := int(binary.LittleEndian.Uint16(attr[1:3]))
		if len(attr) < 3+n {
			return nil
		}
		val := attr[3 : 3+n]
		attr = attr[3+n:]
		if id != 0x03 || len(val) < 10 || !bytesEqual(val[:6], nanSID) {
			continue
		}
		infoLen := int(val[9])
		if len(val) < 10+infoLen || infoLen < 1 {
			continue
		}
		info := val[10 : 10+infoLen]
		return splitODID(info[1:]) // byte 0 is the message counter
	}
	return nil
}

func splitODID(payload []byte) [][]byte {
	if len(payload) >= 3 && payload[0]>>4 == 0xF {
		count := int(payload[2])
		size := int(payload[1])
		if size < ridMessageLen {
			size = ridMessageLen
		}
		rest := payload[3:]
		var out [][]byte
		for i := 0; i < count && len(rest) >= size; i++ {
			msg := make([]byte, ridMessageLen)
			copy(msg, rest[:ridMessageLen])
			out = append(out, msg)
			rest = rest[size:]
		}
		if len(out) > 0 {
			return out
		}
	}
	var out [][]byte
	for len(payload) >= ridMessageLen {
		msg := make([]byte, ridMessageLen)
		copy(msg, payload[:ridMessageLen])
		out = append(out, msg)
		payload = payload[ridMessageLen:]
	}
	return out
}

func mac(b []byte) string {
	if len(b) < 6 {
		return ""
	}
	return fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", b[0], b[1], b[2], b[3], b[4], b[5])
}

func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
