package sigint

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestBeaconCarriesRemoteIDAndSurvey(t *testing.T) {
	t.Parallel()
	basic := make([]byte, 25)
	basic[0] = byte(ridBasicID<<4 | 2)
	copy(basic[2:], []byte("DRONE-1"))
	pack := append([]byte{0xF2, 25, 1}, basic...)
	vendor := append([]byte{0xFA, 0x0B, 0xBC, 0x0D, 1}, pack...)
	ies := ie(0, []byte("cafe"))
	ies = append(ies, ie(3, []byte{6})...)
	ies = append(ies, ie(48, []byte{0, 0})...)
	ies = append(ies, ie(221, vendor)...)
	var beacon []byte
	beacon = append(beacon, 0x80, 0x00, 0, 0)
	beacon = append(beacon, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}...)
	beacon = append(beacon, []byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}...)
	beacon = append(beacon, []byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}...)
	beacon = append(beacon, 0, 0)
	beacon = append(beacon, make([]byte, 8)...)
	beacon = append(beacon, 0x64, 0x00)
	beacon = append(beacon, 0x11, 0x00) // ESS + privacy
	beacon = append(beacon, ies...)
	pkt := append(radiotap(-40, 2437), beacon...)

	frame, ok := ParseRadiotap(pkt)
	if !ok || frame.RSSI != -40 || frame.Channel != 6 {
		t.Fatalf("%+v ok=%v", frame, ok)
	}
	hit := DecodeWifi(frame)
	if len(hit.Observations) != 1 || hit.Observations[0].Name != "cafe" || hit.Observations[0].Encryption != "WPA2" {
		t.Fatalf("%+v", hit.Observations)
	}
	drone, ok := ParseRIDMessages(hit.RID, frame.RSSI, "wifi", time.Unix(1, 0))
	if !ok || drone.ID != "DRONE-1" || drone.RSSI != -40 {
		t.Fatalf("%+v ok=%v", drone, ok)
	}
}

func TestNANAndBLERemoteID(t *testing.T) {
	t.Parallel()
	basic := make([]byte, 25)
	basic[0] = byte(ridBasicID << 4)
	copy(basic[2:], []byte("NAN-1"))
	pack := append([]byte{0xF0, 25, 1}, basic...)
	info := append([]byte{7}, pack...)
	val := append([]byte{}, nanSID...)
	val = append(val, 1, 0, 0x10, byte(len(info)))
	val = append(val, info...)
	var attr []byte
	attr = append(attr, 0x03)
	attr = append(attr, byte(len(val)), byte(len(val)>>8))
	attr = append(attr, val...)
	frame := make([]byte, 24)
	frame[0] = 0xD0
	body := []byte{0x04, 0x09, 0x50, 0x6F, 0x9A, 0x13}
	body = append(body, attr...)
	frame = append(frame, body...)
	msgs := decodeNAN(frame)
	drone, ok := ParseRIDMessages(msgs, -20, "wifi", time.Unix(1, 0))
	if !ok || drone.ID != "NAN-1" {
		t.Fatalf("nan %+v ok=%v", drone, ok)
	}

	adv := []byte{0x1E, 0x16, 0xFA, 0xFF, 0x0D, 1}
	adv = append(adv, basic...)
	ble := RIDFromBLE(adv)
	drone, ok = ParseRIDMessages(ble, -55, "ble", time.Unix(1, 0))
	if !ok || drone.ID != "NAN-1" || drone.Source != "ble" {
		t.Fatalf("ble %+v ok=%v", drone, ok)
	}
}

func TestProbeRequestIsClient(t *testing.T) {
	t.Parallel()
	var req []byte
	req = append(req, 0x40, 0x00, 0, 0)
	req = append(req, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}...)
	req = append(req, []byte{0x11, 0x22, 0x33, 0x44, 0x55, 0x66}...)
	req = append(req, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}...)
	req = append(req, 0, 0)
	req = append(req, ie(0, []byte("cafe"))...)
	hit := DecodeWifi(RadioFrame{Payload: req, RSSI: -70, Channel: 6})
	if len(hit.Observations) != 1 || hit.Observations[0].Kind != "client" || hit.Observations[0].ID != "11:22:33:44:55:66" {
		t.Fatalf("%+v", hit.Observations)
	}
}

func radiotap(rssi int, freq int) []byte {
	p := make([]byte, 15)
	p[2] = 15
	p[4] = 0x2A // flags, channel, signal
	binary.LittleEndian.PutUint16(p[10:12], uint16(freq))
	p[14] = byte(int8(rssi))
	return p
}

func ie(id byte, val []byte) []byte {
	out := []byte{id, byte(len(val))}
	return append(out, val...)
}
