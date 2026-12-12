package sigint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWardriveRefusesHaLowAndExports(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	st := NewStore(dir)
	st.SetClock(func() time.Time { return time.Unix(1_700_000_000, 0).UTC() })
	if _, err := st.StartWardrive(Classify("wlan0", "morse", "mesh point", 915), true); err == nil {
		t.Fatal("halow interface was accepted")
	}
	iface := Classify("wlan1", "mt76x2u", "managed", 2412)
	if _, err := st.StartWardrive(iface, true); err != nil {
		t.Fatal(err)
	}
	st.Note("wifi", "aa:bb:cc:dd:ee:ff", "cafe", 6, -40, 37.7, -122.4, 10)
	st.Note("ble", "11:22:33:44:55:66", "tag", 0, -70, 37.7, -122.4, 10)
	sess, err := st.StopWardrive()
	if err != nil {
		t.Fatal(err)
	}
	if sess.Running || len(sess.Obs) != 2 {
		t.Fatalf("%+v", sess)
	}
	csv := WiGLECSV(sess)
	if !strings.Contains(csv, "cafe") || !strings.Contains(csv, "aa:bb:cc:dd:ee:ff") {
		t.Fatalf("wigle csv:\n%s", csv)
	}
	kml := KML(sess)
	if !strings.Contains(kml, "-122.400000,37.700000") {
		t.Fatalf("kml:\n%s", kml)
	}
	if _, err := os.Stat(filepath.Join(dir, sess.ID+".json")); err != nil {
		t.Fatal(err)
	}
}
