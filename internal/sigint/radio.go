package sigint

import "encoding/binary"

// RadioFrame is one 802.11 frame after the radiotap header is stripped.
type RadioFrame struct {
	RSSI    int
	FreqMHz int
	Channel int
	Payload []byte
}

// ParseRadiotap reads a monitor-mode packet. The signal field is taken
// from the radiotap header. The 802.11 frame begins at the header length.
func ParseRadiotap(packet []byte) (RadioFrame, bool) {
	if len(packet) < 8 || packet[0] != 0 {
		return RadioFrame{}, false
	}
	hdrLen := int(binary.LittleEndian.Uint16(packet[2:4]))
	if hdrLen < 8 || hdrLen > len(packet) {
		return RadioFrame{}, false
	}
	present0 := binary.LittleEndian.Uint32(packet[4:8])
	offset := 8
	word := present0
	for word&(1<<31) != 0 && offset+4 <= hdrLen {
		word = binary.LittleEndian.Uint32(packet[offset : offset+4])
		offset += 4
	}
	present0 &^= 1 << 31
	var frame RadioFrame
	// Bits before the signal field determine its alignment. Only those
	// sizes are required; the 802.11 payload starts at the header length.
	walk := offset
	for bit := 0; bit <= 5; bit++ {
		if present0&(1<<uint(bit)) == 0 {
			continue
		}
		switch bit {
		case 0: // TSFT, align 8
			walk = align(walk, 8)
			walk += 8
		case 1: // Flags
			walk++
		case 2: // Rate
			walk++
		case 3: // Channel, align 2
			walk = align(walk, 2)
			if walk+2 <= hdrLen {
				frame.FreqMHz = int(binary.LittleEndian.Uint16(packet[walk : walk+2]))
				frame.Channel = freqToChannel(frame.FreqMHz)
			}
			walk += 4
		case 4: // FHSS, align 2
			walk = align(walk, 2)
			walk += 2
		case 5: // dBm antenna signal
			if walk < hdrLen {
				frame.RSSI = int(int8(packet[walk]))
			}
			walk++
		}
	}
	payload := packet[hdrLen:]
	if len(payload) >= 4 && present0&(1<<1) != 0 {
		// Flags bit 4 means the FCS is present. Drop it when it fits.
		flagsOff := flagsOffset(packet, hdrLen)
		if flagsOff >= 0 && packet[flagsOff]&0x10 != 0 && len(payload) >= 4 {
			payload = payload[:len(payload)-4]
		}
	}
	frame.Payload = payload
	return frame, true
}

func flagsOffset(packet []byte, hdrLen int) int {
	present0 := binary.LittleEndian.Uint32(packet[4:8])
	if present0&(1<<1) == 0 {
		return -1
	}
	walk := 8
	if present0&(1<<31) != 0 {
		walk += 4
	}
	if present0&(1<<0) != 0 {
		walk = align(walk, 8) + 8
	}
	if walk < hdrLen {
		return walk
	}
	return -1
}

func align(offset, n int) int {
	if n <= 1 {
		return offset
	}
	return (offset + n - 1) & ^(n - 1)
}

func freqToChannel(mhz int) int {
	switch {
	case mhz == 2484:
		return 14
	case mhz >= 2412 && mhz <= 2472:
		return (mhz - 2407) / 5
	case mhz >= 5180 && mhz <= 5885:
		return (mhz - 5000) / 5
	default:
		return 0
	}
}

func channelFreq(ch int) int {
	switch {
	case ch == 14:
		return 2484
	case ch >= 1 && ch <= 13:
		return 2407 + ch*5
	case ch >= 32 && ch <= 177:
		return 5000 + ch*5
	default:
		return 0
	}
}
