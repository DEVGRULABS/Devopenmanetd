package sigint

import "testing"

func TestParseIWRefusesMeshAndAllowsUSB(t *testing.T) {
	t.Parallel()
	text := "" +
		"Interface mesh0\n" +
		"\ttype mesh point\n" +
		"\tchannel 12 (915 MHz), width: 1 MHz\n" +
		"Interface wlan1\n" +
		"\ttype managed\n" +
		"\tchannel 6 (2437 MHz), width: 20 MHz\n"
	got := ParseIW(text, func(name string) string {
		if name == "mesh0" {
			return "morse"
		}
		return "mt76x2u"
	})
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	if err := got[0].AllowMonitor(); err == nil {
		t.Fatal("mesh was allowed")
	}
	if err := got[1].AllowMonitor(); err != nil {
		t.Fatal(err)
	}
}
