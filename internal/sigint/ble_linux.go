//go:build linux

package sigint

import (
	"context"
	"encoding/binary"
	"os"

	"golang.org/x/sys/unix"
)

const (
	hciLESetScanParams    = 0x000B
	hciLESetScanEnable    = 0x000C
	hciLESetExtScanParams = 0x0041
	hciLESetExtScanEnable = 0x0042
	hciOGFLE              = 0x08
)

func liveBLE(ctx context.Context) (<-chan BLEAdv, string, error) {
	if _, err := os.Stat("/sys/class/bluetooth/hci0"); err != nil {
		return nil, "Bluetooth controller not found", err
	}
	fd, err := unix.Socket(unix.AF_BLUETOOTH, unix.SOCK_RAW, unix.BTPROTO_HCI)
	if err != nil {
		return nil, "Bluetooth socket unavailable", err
	}
	if err := unix.Bind(fd, &unix.SockaddrHCI{Dev: 0, Channel: unix.HCI_CHANNEL_RAW}); err != nil {
		unix.Close(fd)
		return nil, "Bluetooth bind failed", err
	}
	tv := unix.Timeval{Usec: 200000}
	_ = unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &tv)
	mode := "Bluetooth LE legacy scan"
	extended := hciCommand(fd, hciOGFLE, hciLESetExtScanParams, []byte{
		0x00,       // own address type: public
		0x00,       // filter policy: unfiltered
		0x05,       // PHYs: 1M and LE Coded (long range)
		0x00,       // 1M scan type: passive
		0x10, 0x00, // interval
		0x10, 0x00, // window
		0x00, // coded scan type: passive
		0x10, 0x00,
		0x10, 0x00,
	}) == nil && hciCommand(fd, hciOGFLE, hciLESetExtScanEnable, []byte{0x01, 0x00, 0x00, 0x00, 0x00, 0x00}) == nil
	if extended {
		mode = "Bluetooth LE scan, 1M and coded PHY"
	} else if err := hciCommand(fd, hciOGFLE, hciLESetScanParams, []byte{0x00, 0x10, 0x00, 0x10, 0x00, 0x00, 0x00}); err != nil {
		unix.Close(fd)
		return nil, "Bluetooth LE scan failed", err
	} else if err := hciCommand(fd, hciOGFLE, hciLESetScanEnable, []byte{0x01, 0x00}); err != nil {
		unix.Close(fd)
		return nil, "Bluetooth LE scan failed", err
	}
	// Buffer absorbs a short advertisement burst so the HCI read does not stall.
	out := make(chan BLEAdv, 32)
	go func() {
		defer close(out)
		defer unix.Close(fd)
		defer func() {
			if extended {
				_ = hciCommand(fd, hciOGFLE, hciLESetExtScanEnable, []byte{0x00, 0x00, 0x00, 0x00, 0x00, 0x00})
			} else {
				_ = hciCommand(fd, hciOGFLE, hciLESetScanEnable, []byte{0x00, 0x00})
			}
		}()
		buf := make([]byte, 512)
		for {
			if ctx.Err() != nil {
				return
			}
			n, err := unix.Read(fd, buf)
			if err == unix.EAGAIN || err == unix.EWOULDBLOCK || err == unix.EINTR {
				continue
			}
			if err != nil || n < 3 {
				return
			}
			for _, adv := range parseHCI(buf[:n]) {
				select {
				case out <- adv:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return out, mode, nil
}

func hciCommand(fd, ogf, ocf int, params []byte) error {
	buf := make([]byte, 3+len(params))
	binary.LittleEndian.PutUint16(buf[0:2], uint16(ogf<<10|ocf))
	buf[2] = byte(len(params))
	copy(buf[3:], params)
	_, err := unix.Write(fd, buf)
	return err
}
