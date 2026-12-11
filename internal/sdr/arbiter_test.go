package sdr

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

func TestParsePowerLine(t *testing.T) {
	t.Parallel()
	stamp, bins, ok := parsePowerLine("2026-12-11, 00:00:01, 108000000, 108020000, 10000.00, 4, -20.5, -21.0")
	if !ok {
		t.Fatal("expected a parse")
	}
	if stamp != "2026-12-11 00:00:01" {
		t.Fatalf("stamp %q", stamp)
	}
	if len(bins) != 2 || bins[0].Hz != 108000000 || bins[1].Hz != 108010000 {
		t.Fatalf("bins %+v", bins)
	}
	if bins[0].Dbm != -20.5 {
		t.Fatalf("dbm %v", bins[0].Dbm)
	}
	if _, _, ok := parsePowerLine(""); ok {
		t.Fatal("empty line parsed")
	}
}

func TestStartRejectsASecondMode(t *testing.T) {
	t.Parallel()
	a := New(Config{
		Probe:   func(context.Context) (bool, string) { return true, "rtl" },
		Command: holdCommand(),
		Now:     func() time.Time { return time.Unix(10, 0).UTC() },
	})
	if err := a.Start(context.Background(), ModeADSB, SpectrumRequest{}); err != nil {
		t.Fatal(err)
	}
	err := a.Start(context.Background(), ModeAIS, SpectrumRequest{})
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("got %v", err)
	}
	if a.Status(context.Background()).Mode != ModeADSB {
		t.Fatalf("mode changed: %+v", a.Status(context.Background()))
	}
	a.Stop()
	if a.Status(context.Background()).Mode != ModeIdle {
		t.Fatal("stop did not release the dongle")
	}
}

func TestSpectrumRequiresADevice(t *testing.T) {
	t.Parallel()
	a := New(Config{
		Probe:   func(context.Context) (bool, string) { return false, "" },
		Command: holdCommand(),
	})
	err := a.Start(context.Background(), ModeSpectrum, SpectrumRequest{})
	if !errors.Is(err, ErrNoDevice) {
		t.Fatalf("got %v", err)
	}
}

func TestSpectrumPublishesBins(t *testing.T) {
	t.Parallel()
	line := "2026-12-11, 00:00:01, 108000000, 108010000, 10000.00, 2, -12.0\n"
	a := New(Config{
		Probe: func(context.Context) (bool, string) { return true, "rtl-sdr" },
		Command: func(ctx context.Context, args ...string) (io.ReadCloser, io.ReadCloser, func() error, error) {
			if args[0] != "rtl_power" {
				t.Fatalf("command %v", args)
			}
			return io.NopCloser(strings.NewReader(line)), nil, func() error {
				<-ctx.Done()
				return nil
			}, nil
		},
	})
	if err := a.Start(context.Background(), ModeSpectrum, SpectrumRequest{}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		st := a.Status(context.Background())
		if len(st.Spectrum) == 1 && st.Spectrum[0].Dbm == -12 && st.HaLowUntouched {
			a.Stop()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("bins never arrived: %+v", a.Status(context.Background()))
}

func TestBadRange(t *testing.T) {
	t.Parallel()
	a := New(Config{
		Probe:   func(context.Context) (bool, string) { return true, "rtl" },
		Command: holdCommand(),
	})
	err := a.Start(context.Background(), ModeSpectrum, SpectrumRequest{StartHz: 200, EndHz: 100, BinHz: 10_000})
	if !errors.Is(err, ErrBadRange) {
		t.Fatalf("got %v", err)
	}
}

func TestAISCommandFeedsAiscot(t *testing.T) {
	t.Parallel()
	line := "!AIVDM,1,1,,A,15M67FC000G?ufb,0*1C\n"
	var got []string
	a := New(Config{
		Probe: func(context.Context) (bool, string) { return true, "rtl-sdr" },
		Command: func(ctx context.Context, args ...string) (io.ReadCloser, io.ReadCloser, func() error, error) {
			got = append([]string(nil), args...)
			return nil, io.NopCloser(strings.NewReader(line)), func() error {
				<-ctx.Done()
				return nil
			}, nil
		},
	})
	if err := a.Start(context.Background(), ModeAIS, SpectrumRequest{}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		st := a.Status(context.Background())
		if len(st.AISSentences) == 1 && st.AISFeed == "udp://127.0.0.1:10110" {
			if len(got) < 6 || got[0] != "rtl_ais" || got[2] != "-h" || got[3] != "127.0.0.1" || got[5] != "10110" {
				t.Fatalf("command %v", got)
			}
			a.Stop()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("sentence never arrived: %+v", a.Status(context.Background()))
}

func holdCommand() Command {
	return func(ctx context.Context, args ...string) (io.ReadCloser, io.ReadCloser, func() error, error) {
		return io.NopCloser(strings.NewReader("")), nil, func() error {
			<-ctx.Done()
			return nil
		}, nil
	}
}
