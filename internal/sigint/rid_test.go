package sigint

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestParseRIDMessages(t *testing.T) {
	t.Parallel()
	basic := make([]byte, 25)
	basic[0] = byte(ridBasicID<<4 | 2)
	copy(basic[2:], []byte("DRONE-1"))
	loc := make([]byte, 25)
	loc[0] = byte(ridLocation<<4 | 2)
	loc[3] = 40 // 10 m/s
	lat := int32(377749000)
	lon := int32(-1224194000)
	binary.LittleEndian.PutUint32(loc[5:9], uint32(lat))
	binary.LittleEndian.PutUint32(loc[9:13], uint32(lon))
	binary.LittleEndian.PutUint16(loc[13:15], 2100) // 50 m after the -1000 offset
	sys := make([]byte, 25)
	sys[0] = byte(ridSystem<<4 | 2)
	opLat := int32(377750000)
	opLon := int32(-1224195000)
	binary.LittleEndian.PutUint32(sys[3:7], uint32(opLat))
	binary.LittleEndian.PutUint32(sys[7:11], uint32(opLon))

	got, ok := ParseRIDMessages([][]byte{basic, loc, sys}, -61, "wifi", time.Unix(10, 0).UTC())
	if !ok {
		t.Fatal("expected a drone")
	}
	if got.ID != "DRONE-1" || got.SpeedMps != 10 || got.RSSI != -61 {
		t.Fatalf("%+v", got)
	}
	if got.Lat < 37.7 || got.Lat > 37.8 || got.OperatorLat == 0 {
		t.Fatalf("coords %+v", got)
	}
	if got.Alert != "" {
		t.Fatalf("unexpected alert %q", got.Alert)
	}
}

func TestParseRIDAlertsWhenOperatorMissing(t *testing.T) {
	t.Parallel()
	basic := make([]byte, 25)
	basic[0] = byte(ridBasicID << 4)
	copy(basic[2:], []byte("X"))
	got, ok := ParseRIDMessages([][]byte{basic}, -70, "ble", time.Unix(1, 0))
	if !ok || got.Alert == "" {
		t.Fatalf("%+v ok=%v", got, ok)
	}
}
