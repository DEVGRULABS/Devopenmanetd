package sigint

import (
	"fmt"
	"time"
)

// CotEvent is a minimal Cursor-on-Target atom for one Remote ID contact.
// It is only sent when a TAK endpoint is configured. The default is off.
func CotEvent(d Drone, now time.Time) string {
	stale := now.UTC().Add(30 * time.Second).Format(time.RFC3339)
	when := now.UTC().Format(time.RFC3339)
	return fmt.Sprintf(
		`<event version="2.0" uid="rid-%s" type="a-f-A-M-H-Q" time="%s" start="%s" stale="%s" how="m-g"><point lat="%.6f" lon="%.6f" hae="%.1f" ce="9999999" le="9999999"/><detail><contact callsign="%s"/><remarks>DEVGRULABS remote ID rssi %d</remarks></detail></event>`,
		xml(d.ID), when, when, stale, d.Lat, d.Lon, d.AltM, xml(d.ID), d.RSSI,
	)
}
