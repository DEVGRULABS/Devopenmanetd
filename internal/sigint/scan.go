package sigint

import (
	"bufio"
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// ParseIWScan reads `iw dev <iface> scan` text. BSS lines identify an AP.
// The survey stays on the interface the operator selected; callers must
// already have refused the HaLow, mesh, and AP radios.
func ParseIWScan(text string) []Observation {
	var out []Observation
	var cur *Observation
	flush := func() {
		if cur != nil && cur.ID != "" {
			out = append(out, *cur)
		}
		cur = nil
	}
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "BSS ") {
			flush()
			id := strings.TrimPrefix(line, "BSS ")
			if i := strings.IndexByte(id, '('); i >= 0 {
				id = id[:i]
			}
			cur = &Observation{Kind: "wifi", ID: strings.TrimSpace(id)}
			continue
		}
		if cur == nil {
			continue
		}
		switch {
		case strings.HasPrefix(line, "SSID:"):
			cur.Name = strings.TrimSpace(strings.TrimPrefix(line, "SSID:"))
		case strings.HasPrefix(line, "signal:"):
			fields := strings.Fields(strings.TrimPrefix(line, "signal:"))
			if len(fields) > 0 {
				if v, err := strconv.ParseFloat(fields[0], 64); err == nil {
					cur.RSSI = int(v)
				}
			}
		case strings.HasPrefix(line, "DS Parameter set: channel"):
			fields := strings.Fields(line)
			if len(fields) > 0 {
				cur.Channel, _ = strconv.Atoi(fields[len(fields)-1])
			}
		}
	}
	flush()
	return out
}

// ParseLEScan reads `hcitool lescan` lines: "AA:BB:CC:DD:EE:FF name".
func ParseLEScan(text string) []Observation {
	var out []Observation
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 || !strings.Contains(fields[0], ":") {
			continue
		}
		out = append(out, Observation{
			Kind: "ble",
			ID:   fields[0],
			Name: strings.Join(fields[1:], " "),
		})
	}
	return out
}

// SurveyLocal runs one Wi-Fi scan on the selected interface and, when
// requested, a short onboard Bluetooth LE scan. Missing tools yield no rows.
func SurveyLocal(iface string, ble bool) []Observation {
	var out []Observation
	if raw, err := exec.Command("iw", "dev", iface, "scan").Output(); err == nil {
		out = append(out, ParseIWScan(string(raw))...)
	}
	if !ble {
		return out
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	raw, _ := exec.CommandContext(ctx, "hcitool", "lescan", "--duplicates").CombinedOutput()
	out = append(out, ParseLEScan(string(raw))...)
	return out
}
