// Package sdr owns the RTL-SDR dongle. One mode runs at a time:
// idle, spectrum, adsb, or ais. HaLow (902–928 MHz) configuration is
// never read or written here; this package only starts and stops
// receive-side processes.
package sdr

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Mode string

const (
	ModeIdle     Mode = "idle"
	ModeSpectrum Mode = "spectrum"
	ModeADSB     Mode = "adsb"
	ModeAIS      Mode = "ais"

	// AISNMEAHost is where rtl_ais sends AIVDM sentences. aiscot listens
	// here when that service is enabled. The service is not started at boot.
	AISNMEAHost = "127.0.0.1"
	AISNMEAPort = "10110"

	// Defaults sit in VHF airband and marine, clear of the HaLow allocation.
	defaultStartHz int64 = 108_000_000
	defaultEndHz   int64 = 174_000_000
	defaultBinHz   int64 = 10_000
	ADSBHTTPPort         = 8090
)

var (
	ErrBusy     = errors.New("sdr dongle is owned by another mode")
	ErrNoDevice = errors.New("no rtl-sdr device detected")
	ErrBadRange = errors.New("frequency range is invalid")
)

type SpectrumRequest struct {
	StartHz int64 `json:"start_hz"`
	EndHz   int64 `json:"end_hz"`
	BinHz   int64 `json:"bin_hz"`
	Gain    int   `json:"gain"`
}

type Bin struct {
	Hz  int64   `json:"hz"`
	Dbm float64 `json:"dbm"`
}

type Status struct {
	Mode           Mode       `json:"mode"`
	DevicePresent  bool       `json:"device_present"`
	DeviceName     string     `json:"device_name"`
	Message        string     `json:"message"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	Spectrum       []Bin      `json:"spectrum,omitempty"`
	ADSBPort       int        `json:"adsb_port,omitempty"`
	AISFeed        string     `json:"ais_feed,omitempty"`
	AISSentences   []string   `json:"ais_sentences,omitempty"`
	HaLowUntouched bool       `json:"halow_untouched"`
}

// Command starts a process and returns its stdout. The context cancels the
// process. Tests inject this so the arbiter never touches a real dongle.
// Command starts a process. stdout carries rtl_power CSV. stderr carries
// rtl_ais NMEA when -n is set. Either reader may be nil.
type Command func(ctx context.Context, args ...string) (stdout, stderr io.ReadCloser, wait func() error, err error)

type Config struct {
	Probe   func(ctx context.Context) (bool, string)
	Command Command
	Now     func() time.Time
}

type Arbiter struct {
	probe   func(ctx context.Context) (bool, string)
	command Command
	now     func() time.Time

	mu        sync.Mutex
	mode      Mode
	message   string
	device    string
	present   bool
	started   time.Time
	hasStart  bool
	spectrum  []Bin
	cancel    context.CancelFunc
	gen       uint64
	sweepMark string
	sweepBins []Bin
	ais       []string
}

func New(cfg Config) *Arbiter {
	a := &Arbiter{
		probe:   cfg.Probe,
		command: cfg.Command,
		now:     cfg.Now,
		mode:    ModeIdle,
	}
	if a.probe == nil {
		a.probe = defaultProbe
	}
	if a.command == nil {
		a.command = defaultCommand
	}
	if a.now == nil {
		a.now = time.Now
	}
	return a
}

func (a *Arbiter) Status(ctx context.Context) Status {
	present, name := a.probe(ctx)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.present = present
	a.device = name
	st := a.snapshotLocked()
	return st
}

func (a *Arbiter) snapshotLocked() Status {
	st := Status{
		Mode:           a.mode,
		DevicePresent:  a.present,
		DeviceName:     a.device,
		Message:        a.message,
		HaLowUntouched: true,
	}
	if a.hasStart {
		started := a.started
		st.StartedAt = &started
	}
	if len(a.spectrum) > 0 {
		st.Spectrum = append([]Bin(nil), a.spectrum...)
	}
	if a.mode == ModeADSB {
		st.ADSBPort = ADSBHTTPPort
	}
	if a.mode == ModeAIS {
		st.AISFeed = "udp://" + AISNMEAHost + ":" + AISNMEAPort
		if len(a.ais) > 0 {
			st.AISSentences = append([]string(nil), a.ais...)
		}
	}
	return st
}

func (a *Arbiter) Stop() {
	a.mu.Lock()
	cancel := a.cancel
	a.cancel = nil
	a.mode = ModeIdle
	a.hasStart = false
	a.message = "idle"
	a.spectrum = nil
	a.sweepBins = nil
	a.sweepMark = ""
	a.ais = nil
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *Arbiter) Start(ctx context.Context, mode Mode, spec SpectrumRequest) error {
	switch mode {
	case ModeIdle:
		a.Stop()
		return nil
	case ModeSpectrum, ModeADSB, ModeAIS:
	default:
		return fmt.Errorf("unknown mode %q", mode)
	}

	spec = applyDefaults(spec)
	if mode == ModeSpectrum {
		if err := validateSpectrum(spec); err != nil {
			return err
		}
	}

	present, name := a.probe(ctx)
	if !present {
		return ErrNoDevice
	}

	a.mu.Lock()
	if a.mode != ModeIdle && a.mode != mode {
		current := a.mode
		a.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrBusy, current)
	}
	// Restarting the same mode replaces the process so a new frequency
	// range takes effect.
	cancelPrev := a.cancel
	a.mu.Unlock()
	if cancelPrev != nil {
		cancelPrev()
	}

	jobCtx, cancel := context.WithCancel(context.Background())
	stdout, stderr, wait, err := a.command(jobCtx, commandLine(mode, spec)...)
	if err != nil {
		cancel()
		return err
	}

	now := a.now()
	a.mu.Lock()
	a.gen++
	gen := a.gen
	a.cancel = cancel
	a.mode = mode
	a.started = now
	a.hasStart = true
	a.present = true
	a.device = name
	a.message = string(mode)
	a.spectrum = nil
	a.ais = nil
	a.mu.Unlock()

	if mode == ModeSpectrum && stdout != nil {
		go a.readPower(jobCtx, stdout)
	} else if stdout != nil {
		go func() { _, _ = io.Copy(io.Discard, stdout) }()
	}
	if mode == ModeAIS && stderr != nil {
		go a.readAIS(jobCtx, stderr)
	} else if stderr != nil {
		go func() { _, _ = io.Copy(io.Discard, stderr) }()
	}
	go func() {
		err := wait()
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.gen != gen {
			return
		}
		if jobCtx.Err() == nil && err != nil {
			a.message = err.Error()
		}
	}()
	return nil
}

func (a *Arbiter) readPower(ctx context.Context, stdout io.ReadCloser) {
	defer stdout.Close()
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		if ctx.Err() != nil {
			return
		}
		stamp, bins, ok := parsePowerLine(sc.Text())
		if !ok {
			continue
		}
		a.mu.Lock()
		if a.sweepMark != stamp && len(a.sweepBins) > 0 {
			a.spectrum = a.sweepBins
			a.sweepBins = nil
		}
		a.sweepMark = stamp
		a.sweepBins = append(a.sweepBins, bins...)
		a.spectrum = append([]Bin(nil), a.sweepBins...)
		a.mu.Unlock()
	}
}

func applyDefaults(spec SpectrumRequest) SpectrumRequest {
	if spec.StartHz == 0 {
		spec.StartHz = defaultStartHz
	}
	if spec.EndHz == 0 {
		spec.EndHz = defaultEndHz
	}
	if spec.BinHz == 0 {
		spec.BinHz = defaultBinHz
	}
	return spec
}

func validateSpectrum(spec SpectrumRequest) error {
	if spec.StartHz <= 0 || spec.EndHz <= spec.StartHz {
		return ErrBadRange
	}
	if spec.EndHz-spec.StartHz > 2_000_000_000 {
		return ErrBadRange
	}
	if spec.BinHz < 1_000 || spec.BinHz > 1_000_000 {
		return ErrBadRange
	}
	if spec.Gain < 0 || spec.Gain > 50 {
		return fmt.Errorf("gain %d is outside 0–50 dB", spec.Gain)
	}
	return nil
}

func commandLine(mode Mode, spec SpectrumRequest) []string {
	switch mode {
	case ModeSpectrum:
		gain := "0"
		if spec.Gain > 0 {
			gain = strconv.Itoa(spec.Gain)
		}
		return []string{
			"rtl_power",
			"-f", fmt.Sprintf("%d:%d:%d", spec.StartHz, spec.EndHz, spec.BinHz),
			"-g", gain,
			"-i", "2",
			"-",
		}
	case ModeADSB:
		return []string{"dump1090", "--net", "--net-http-port", strconv.Itoa(ADSBHTTPPort), "--quiet"}
	case ModeAIS:
		// -n copies NMEA to stderr for the UI. -h/-P is the UDP feed aiscot
		// already listens on (LISTEN_HOST/LISTEN_PORT in aiscot.ini).
		return []string{"rtl_ais", "-n", "-h", AISNMEAHost, "-P", AISNMEAPort}
	default:
		return []string{"true"}
	}
}

// parsePowerLine reads one rtl_power CSV row.
// date, time, hz_low, hz_high, hz_step, samples, dB...
func parsePowerLine(line string) (string, []Bin, bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", nil, false
	}
	parts := strings.Split(line, ",")
	if len(parts) < 7 {
		return "", nil, false
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	low, err1 := strconv.ParseInt(parts[2], 10, 64)
	step, err2 := strconv.ParseFloat(parts[4], 64)
	if err1 != nil || err2 != nil || step <= 0 {
		return "", nil, false
	}
	bins := make([]Bin, 0, len(parts)-6)
	for i, raw := range parts[6:] {
		db, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			continue
		}
		bins = append(bins, Bin{Hz: low + int64(float64(i)*step), Dbm: db})
	}
	if len(bins) == 0 {
		return "", nil, false
	}
	return parts[0] + " " + parts[1], bins, true
}

func defaultProbe(ctx context.Context) (bool, string) {
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "rtl_test", "-t")
	out, err := cmd.CombinedOutput()
	text := string(out)
	if err != nil && !strings.Contains(text, "Found") {
		return false, ""
	}
	if strings.Contains(text, "Found") {
		return true, firstLine(text)
	}
	return err == nil, ""
}

func (a *Arbiter) readAIS(ctx context.Context, stderr io.ReadCloser) {
	defer stderr.Close()
	sc := bufio.NewScanner(stderr)
	for sc.Scan() {
		if ctx.Err() != nil {
			return
		}
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "!AIVD") {
			continue
		}
		a.mu.Lock()
		a.ais = append(a.ais, line)
		if len(a.ais) > 20 {
			a.ais = a.ais[len(a.ais)-20:]
		}
		a.mu.Unlock()
	}
}

func defaultCommand(ctx context.Context, args ...string) (io.ReadCloser, io.ReadCloser, func() error, error) {
	if len(args) == 0 {
		return nil, nil, nil, errors.New("empty command")
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, nil, nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, nil, err
	}
	return stdout, stderr, cmd.Wait, nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}
