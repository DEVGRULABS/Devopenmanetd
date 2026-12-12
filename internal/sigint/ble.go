package sigint

import "fmt"

// BLE advertisement Remote ID is service data for UUID 0xFFFA.
// The application code 0x0D and a one-byte counter precede the
// OpenDroneID message. Bluetooth 4 carries one 25-byte message.
// Bluetooth 5 extended and long-range advertisements carry a pack.

const (
	bleServiceData = 0x16
	bleASTMUUID    = 0xFFFA
	bleAppCode     = 0x0D
)

// BLEAdv is one advertising report from the onboard controller.
type BLEAdv struct {
	Addr string
	RSSI int
	Data []byte
	PHY  string
}

// RIDFromBLE walks advertising data for the ASTM Remote ID service.
func RIDFromBLE(data []byte) [][]byte {
	for len(data) >= 2 {
		n := int(data[0])
		if n == 0 || len(data) < 1+n {
			return nil
		}
		typ := data[1]
		val := data[2 : 1+n]
		data = data[1+n:]
		if typ != bleServiceData || len(val) < 4 {
			continue
		}
		uuid := int(val[0]) | int(val[1])<<8
		if uuid != bleASTMUUID || val[2] != bleAppCode {
			continue
		}
		return splitODID(val[4:])
	}
	return nil
}

func parseHCI(pkt []byte) []BLEAdv {
	if len(pkt) == 0 {
		return nil
	}
	if pkt[0] == 0x04 {
		pkt = pkt[1:]
	}
	if len(pkt) < 3 || pkt[0] != 0x3E {
		return nil
	}
	body := pkt[3:]
	switch pkt[2] {
	case 0x02:
		return parseLegacyAdv(body)
	case 0x0D:
		return parseExtAdv(body)
	default:
		return nil
	}
}

func parseLegacyAdv(body []byte) []BLEAdv {
	if len(body) < 1 {
		return nil
	}
	n := int(body[0])
	rest := body[1:]
	var out []BLEAdv
	for i := 0; i < n && len(rest) >= 10; i++ {
		addr := leMAC(rest[2:8])
		dlen := int(rest[8])
		if len(rest) < 10+dlen {
			break
		}
		data := append([]byte(nil), rest[9:9+dlen]...)
		rssi := int(int8(rest[9+dlen]))
		out = append(out, BLEAdv{Addr: addr, RSSI: rssi, Data: data, PHY: "1M"})
		rest = rest[10+dlen:]
	}
	return out
}

func parseExtAdv(body []byte) []BLEAdv {
	if len(body) < 1 {
		return nil
	}
	n := int(body[0])
	rest := body[1:]
	var out []BLEAdv
	for i := 0; i < n && len(rest) >= 25; i++ {
		addr := leMAC(rest[3:9])
		secondary := rest[10]
		rssi := int(int8(rest[13]))
		dlen := int(rest[24])
		if len(rest) < 25+dlen {
			break
		}
		phy := "1M"
		if secondary == 0x03 {
			phy = "coded"
		}
		data := append([]byte(nil), rest[25:25+dlen]...)
		out = append(out, BLEAdv{Addr: addr, RSSI: rssi, Data: data, PHY: phy})
		rest = rest[25+dlen:]
	}
	return out
}

func leMAC(b []byte) string {
	if len(b) < 6 {
		return ""
	}
	return fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", b[5], b[4], b[3], b[2], b[1], b[0])
}
