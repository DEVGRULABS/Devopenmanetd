package sigint

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	iwIface = regexp.MustCompile(`^Interface (\S+)`)
	iwType  = regexp.MustCompile(`^\s+type (.+)$`)
	iwFreq  = regexp.MustCompile(`\((\d+) MHz\)`)
)

// ParseIW turns `iw dev` text into classified interfaces. driverFor may be nil.
func ParseIW(text string, driverFor func(name string) string) []Iface {
	if driverFor == nil {
		driverFor = func(string) string { return "" }
	}
	var out []Iface
	var name, kind string
	var freq int
	flush := func() {
		if name == "" {
			return
		}
		out = append(out, Classify(name, driverFor(name), kind, freq))
		name, kind, freq = "", "", 0
	}
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := sc.Text()
		if m := iwIface.FindStringSubmatch(line); m != nil {
			flush()
			name = m[1]
			continue
		}
		if m := iwType.FindStringSubmatch(line); m != nil {
			kind = m[1]
		}
		if m := iwFreq.FindStringSubmatch(line); m != nil {
			freq, _ = strconv.Atoi(m[1])
		}
	}
	flush()
	return out
}

// ListLocal shells out to `iw dev` on the node. A missing tool yields no
// interfaces rather than an error, so the UI can still explain the gap.
func ListLocal() []Iface {
	out, err := exec.Command("iw", "dev").Output()
	if err != nil {
		return nil
	}
	return ParseIW(string(out), sysfsDriver)
}

func sysfsDriver(name string) string {
	link, err := os.Readlink(filepath.Join("/sys/class/net", name, "device/driver"))
	if err != nil {
		return ""
	}
	return filepath.Base(link)
}
