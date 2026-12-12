package sigint

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// ErrFallback means monitor mode could not be enabled, so wardriving
// should use a managed-mode scan instead.
var ErrFallback = errors.New("monitor mode unavailable")

// Runner executes a single command without a shell. argv[0] is the program.
type Runner func(ctx context.Context, argv ...string) ([]byte, error)

// PacketSource reads monitor-mode packets until Close or the context ends.
type PacketSource interface {
	Read(ctx context.Context) ([]byte, error)
	Close() error
}

// Capture puts one external adapter into monitor mode and shares it
// between Remote ID and wardriving. It never runs a command against an
// interface that failed AllowMonitor.
type Capture struct {
	mu sync.Mutex // protects the fields below
	h  *Handler

	name     string
	drones   bool
	wardrive bool
	cameras  bool
	channels []int
	channel  int
	monitor  bool
	bleState string
	detail   string
	ctx      context.Context
	bleOn    bool
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	dwell    time.Duration
	run      Runner
	open     func(string) (PacketSource, error)
	bleScan  func(context.Context) (<-chan BLEAdv, string, error)
}

func NewCapture(h *Handler, run Runner, open func(string) (PacketSource, error), ble func(context.Context) (<-chan BLEAdv, string, error)) *Capture {
	return &Capture{h: h, run: run, open: open, bleScan: ble, dwell: 250 * time.Millisecond}
}

// Status is the adapter arbiter as the UI shows it.
type Status struct {
	Iface          string `json:"iface"`
	Monitor        bool   `json:"monitor"`
	Drones         bool   `json:"drones"`
	Wardrive       bool   `json:"wardrive"`
	Cameras        bool   `json:"cameras"`
	Channel        int    `json:"channel"`
	Channels       []int  `json:"channels"`
	BLE            string `json:"ble"`
	AdapterPresent bool   `json:"adapter_present"`
	Detail         string `json:"detail"`
}

func (c *Capture) Status(ifaces []Iface) Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := Status{
		Iface: c.name, Monitor: c.monitor, Drones: c.drones, Wardrive: c.wardrive, Cameras: c.cameras,
		Channel: c.channel, Channels: append([]int(nil), c.channels...),
		BLE: c.bleState, Detail: c.detail,
	}
	for _, iface := range ifaces {
		if iface.USB && iface.MonitorOK {
			st.AdapterPresent = true
			break
		}
	}
	if !st.AdapterPresent && st.Detail == "" {
		st.Detail = "No USB adapter attached. Plug in an MT7612U, MT7921AU, or RTL8812AU. The HaLow mesh is not used."
	}
	return st
}

func (c *Capture) Monitoring() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.monitor
}

// Start enables drones, wardrive, and camera watch on one adapter and one hop list.
func (c *Capture) Start(iface Iface, drones, ward, cameras, ble bool, channels []int) error {
	if err := iface.AllowMonitor(); err != nil {
		return err
	}
	if (drones || cameras) && !iface.USB {
		return fmt.Errorf("this survey needs a USB adapter (MT7612U, MT7921AU, or RTL8812AU)")
	}
	if len(channels) == 0 {
		channels = []int{6, 149}
	}
	c.mu.Lock()
	same := c.cancel != nil && c.name == iface.Name
	other := c.cancel != nil && c.name != iface.Name
	c.mu.Unlock()
	if other {
		return fmt.Errorf("adapter %s is already in monitor mode", c.currentName())
	}
	if !same {
		if err := c.enter(iface); err != nil {
			if ward && !drones && !cameras {
				return ErrFallback
			}
			return err
		}
		ctx, cancel := context.WithCancel(context.Background())
		src, err := c.open(iface.Name)
		if err != nil {
			cancel()
			_ = c.restore(iface.Name)
			if ward && !drones && !cameras {
				return ErrFallback
			}
			return err
		}
		c.mu.Lock()
		c.cancel = cancel
		c.ctx = ctx
		c.name = iface.Name
		c.monitor = true
		c.channels = append([]int(nil), channels...)
		if drones {
			c.drones = true
		}
		if ward {
			c.wardrive = true
		}
		if cameras {
			c.cameras = true
		}
		if ble && c.bleScan != nil {
			c.bleOn = true
		}
		c.detail = ""
		c.mu.Unlock()
		c.wg.Add(1)
		go c.readLoop(ctx, src)
		c.wg.Add(1)
		go c.hopLoop(ctx, iface.Name)
		if ble && c.bleScan != nil {
			c.wg.Add(1)
			go c.bleLoop(ctx)
		}
		return nil
	}
	c.mu.Lock()
	needBLE := ble && !c.bleOn && c.bleScan != nil && c.ctx != nil
	ctx := c.ctx
	if needBLE {
		c.bleOn = true
	}
	c.mu.Unlock()
	if needBLE {
		c.wg.Add(1)
		go c.bleLoop(ctx)
	}
	c.mu.Lock()
	if drones {
		c.drones = true
	}
	if ward {
		c.wardrive = true
	}
	if cameras {
		c.cameras = true
	}
	c.channels = append([]int(nil), channels...)
	c.mu.Unlock()
	return nil
}

func (c *Capture) Stop(drones, ward, cameras bool) {
	c.mu.Lock()
	if drones {
		c.drones = false
	}
	if ward {
		c.wardrive = false
	}
	if cameras {
		c.cameras = false
	}
	idle := !c.drones && !c.wardrive && !c.cameras
	cancel := c.cancel
	name := c.name
	c.mu.Unlock()
	if !idle || cancel == nil {
		return
	}
	cancel()
	c.wg.Wait()
	_ = c.restore(name)
	c.mu.Lock()
	c.cancel = nil
	c.ctx = nil
	c.bleOn = false
	c.monitor = false
	c.name = ""
	c.channel = 0
	c.mu.Unlock()
}

func (c *Capture) currentName() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.name
}

func (c *Capture) enter(iface Iface) error {
	if err := iface.AllowMonitor(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	name := iface.Name
	steps := [][]string{
		{"ip", "link", "set", name, "down"},
		{"iw", "dev", name, "set", "type", "monitor"},
		{"ip", "link", "set", name, "up"},
	}
	for _, step := range steps {
		if _, err := c.run(ctx, step...); err != nil {
			_ = c.restore(name)
			return fmt.Errorf("monitor mode on %s failed: %w", name, err)
		}
	}
	return nil
}

func (c *Capture) restore(name string) error {
	if !validIfaceName(name) {
		return fmt.Errorf("refusing to restore %q", name)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err1 := c.run(ctx, "ip", "link", "set", name, "down")
	_, err2 := c.run(ctx, "iw", "dev", name, "set", "type", "managed")
	_, err3 := c.run(ctx, "ip", "link", "set", name, "up")
	return errors.Join(err1, err2, err3)
}

func (c *Capture) readLoop(ctx context.Context, src PacketSource) {
	defer c.wg.Done()
	defer src.Close()
	for {
		pkt, err := src.Read(ctx)
		if err != nil {
			return
		}
		c.handle(pkt)
	}
}

func (c *Capture) handle(pkt []byte) {
	frame, ok := ParseRadiotap(pkt)
	if !ok {
		return
	}
	hit := DecodeWifi(frame)
	drones, ward := c.interests()
	now := c.h.Store.now()
	if drones && len(hit.RID) > 0 {
		if drone, ok := ParseRIDMessages(hit.RID, frame.RSSI, "wifi", now); ok {
			c.h.Store.ObserveDrone(drone)
		}
	}
	if c.watchingCameras() {
		if cam, ok := MatchWifiFrame(frame); ok {
			cam.Lat, cam.Lon, cam.AltM = c.fix()
			cam.LastSeen = now
			c.h.Store.ObserveCamera(cam)
		}
	}
	if !ward {
		return
	}
	lat, lon, alt := c.fix()
	for _, obs := range hit.Observations {
		if obs.Lat == 0 && obs.Lon == 0 {
			obs.Lat, obs.Lon, obs.AltM = lat, lon, alt
		}
		if obs.Channel == 0 {
			obs.Channel = frame.Channel
		}
		c.h.Store.NoteObs(obs)
	}
}

func (c *Capture) hopLoop(ctx context.Context, name string) {
	defer c.wg.Done()
	dwell := c.dwell
	if dwell <= 0 {
		dwell = 250 * time.Millisecond
	}
	for {
		channels := c.channelList()
		for _, ch := range channels {
			if ctx.Err() != nil {
				return
			}
			freq := channelFreq(ch)
			if freq >= 902 && freq <= 928 {
				continue
			}
			hopCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			_, _ = c.run(hopCtx, "iw", "dev", name, "set", "channel", fmt.Sprintf("%d", ch))
			cancel()
			c.mu.Lock()
			c.channel = ch
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-time.After(dwell):
			}
		}
	}
}

func (c *Capture) bleLoop(ctx context.Context) {
	defer c.wg.Done()
	ch, status, err := c.bleScan(ctx)
	c.mu.Lock()
	c.bleState = status
	c.mu.Unlock()
	if err != nil || ch == nil {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case adv, ok := <-ch:
			if !ok {
				return
			}
			c.onBLE(adv)
		}
	}
}

func (c *Capture) onBLE(adv BLEAdv) {
	drones, ward := c.interests()
	now := c.h.Store.now()
	if drones {
		if drone, ok := ParseRIDMessages(RIDFromBLE(adv.Data), adv.RSSI, "ble", now); ok {
			c.h.Store.ObserveDrone(drone)
		}
	}
	if c.watchingCameras() {
		if cam, ok := MatchBLE(adv); ok {
			cam.Lat, cam.Lon, cam.AltM = c.fix()
			cam.LastSeen = now
			c.h.Store.ObserveCamera(cam)
		}
	}
	if ward && adv.Addr != "" {
		lat, lon, alt := c.fix()
		c.h.Store.NoteObs(Observation{
			Kind: "ble", ID: adv.Addr, Name: adv.PHY, RSSI: adv.RSSI,
			Lat: lat, Lon: lon, AltM: alt,
		})
	}
}

func (c *Capture) watchingCameras() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cameras
}

func (c *Capture) interests() (drones, ward bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.drones, c.wardrive
}

func (c *Capture) channelList() []int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.channels) == 0 {
		return []int{6, 149}
	}
	return append([]int(nil), c.channels...)
}

func (c *Capture) fix() (lat, lon, alt float64) {
	if c.h.Fix != nil {
		return c.h.Fix()
	}
	return 0, 0, 0
}

// ParseChannelList accepts "6,149" or "6 149". Unknown and HaLow
// frequencies are dropped. An empty list becomes channel 6 and 149.
func ParseChannelList(text string) []int {
	text = strings.ReplaceAll(text, ",", " ")
	var out []int
	seen := map[int]bool{}
	for _, field := range strings.Fields(text) {
		var ch int
		if _, err := fmt.Sscanf(field, "%d", &ch); err != nil {
			continue
		}
		freq := channelFreq(ch)
		if freq == 0 || (freq >= 902 && freq <= 928) || seen[ch] {
			continue
		}
		if ch > 14 && !fiveGHzChannel(ch) {
			continue
		}
		seen[ch] = true
		out = append(out, ch)
	}
	if len(out) == 0 {
		return []int{6, 149}
	}
	return out
}

func fiveGHzChannel(ch int) bool {
	switch ch {
	case 36, 40, 44, 48, 52, 56, 60, 64,
		100, 104, 108, 112, 116, 120, 124, 128, 132, 136, 140, 144,
		149, 153, 157, 161, 165:
		return true
	default:
		return false
	}
}
