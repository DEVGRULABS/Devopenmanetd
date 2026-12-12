package sigint

import (
	"strings"
	"testing"
	"time"
)

func TestCotEvent(t *testing.T) {
	t.Parallel()
	got := CotEvent(Drone{ID: "DRONE-1", Lat: 37.7, Lon: -122.4, AltM: 50, RSSI: -61}, time.Unix(10, 0).UTC())
	if !strings.Contains(got, `uid="rid-DRONE-1"`) || !strings.Contains(got, `lat="37.700000"`) {
		t.Fatal(got)
	}
}
