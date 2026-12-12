package sigint

import "testing"

func TestClassifyRefusesHaLowMeshAndAP(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   Iface
	}{
		{"freq", Classify("wlan0", "morse", "mesh point", 915)},
		{"driver", Classify("halow0", "morse_sdio", "managed", 0)},
		{"mesh", Classify("mesh0", "mt76", "mesh point", 5180)},
		{"ap", Classify("phy0-ap0", "brcmfmac", "AP", 2437)},
	}
	for _, tc := range cases {
		if err := tc.in.AllowMonitor(); err == nil {
			t.Fatalf("%s was allowed: %+v", tc.name, tc.in)
		}
	}
}

func TestClassifyAllowsUSBStation(t *testing.T) {
	t.Parallel()
	got := Classify("wlan1", "mt76x2u", "managed", 2412)
	if err := got.AllowMonitor(); err != nil {
		t.Fatal(err)
	}
	if got.Role != RoleStation || !got.USB {
		t.Fatalf("role %s usb %v", got.Role, got.USB)
	}
}

func TestClassifyWarnsOnboardWiFi(t *testing.T) {
	t.Parallel()
	got := Classify("wlan0", "brcmfmac", "managed", 2437)
	if err := got.AllowMonitor(); err != nil {
		t.Fatal(err)
	}
	if got.Recommendation == "" {
		t.Fatal("expected the onboard-radio recommendation")
	}
}
