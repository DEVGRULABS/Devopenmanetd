// Package sigint is the operator survey surface: Remote ID, wardriving,
// and the rules for which radios those jobs may touch. The MM8108 HaLow
// mesh and any AP or 802.11s interface are never switched to monitor mode.
package sigint

import (
	"fmt"
	"strings"
)

type Role string

const (
	RoleHaLow   Role = "halow"
	RoleMesh    Role = "mesh"
	RoleAP      Role = "ap"
	RoleStation Role = "station"
	RoleOther   Role = "other"
)

type Iface struct {
	Name           string `json:"name"`
	Role           Role   `json:"role"`
	Driver         string `json:"driver"`
	FrequencyMHz   int    `json:"frequency_mhz"`
	MonitorOK      bool   `json:"monitor_ok"`
	USB            bool   `json:"usb"`
	Reason         string `json:"reason"`
	Recommendation string `json:"recommendation,omitempty"`
}

// Classify decides whether an interface may enter monitor mode.
// iwType is the `iw dev` type (managed, AP, mesh point, monitor, ...).
// A frequency in 902–928 MHz, or a Morse/HaLow driver, is the mesh radio.
func Classify(name, driver, iwType string, freqMHz int) Iface {
	iface := Iface{
		Name:         name,
		Driver:       driver,
		FrequencyMHz: freqMHz,
		Role:         RoleOther,
	}
	kind := strings.ToLower(iwType)
	drv := strings.ToLower(driver)
	switch {
	case freqMHz >= 902 && freqMHz <= 928:
		iface.Role = RoleHaLow
		iface.Reason = "902–928 MHz is the HaLow mesh radio"
	case strings.Contains(drv, "morse"):
		iface.Role = RoleHaLow
		iface.Reason = "Morse HaLow driver"
	case strings.Contains(kind, "mesh"):
		iface.Role = RoleMesh
		iface.Reason = "802.11s mesh interface"
	case kind == "ap" || strings.Contains(kind, "ap"):
		iface.Role = RoleAP
		iface.Reason = "access-point interface"
	case kind == "managed" || kind == "station" || kind == "monitor":
		iface.Role = RoleStation
		iface.MonitorOK = true
		iface.Reason = "station or monitor interface"
		iface.USB = usbDriver(drv)
		if strings.Contains(drv, "brcmfmac") {
			iface.Recommendation = "Onboard Pi Wi-Fi monitor mode is limited. An external USB adapter (MT7612U, MT7921AU, or RTL8812AU) is the reliable choice."
		}
	default:
		iface.Role = RoleOther
		iface.MonitorOK = true
		iface.Reason = "not a mesh, AP, or HaLow interface"
	}
	if !iface.MonitorOK && iface.Recommendation == "" {
		iface.Recommendation = "Select a USB Wi-Fi adapter. The HaLow mesh and AP interfaces stay in service."
	}
	return iface
}

func (i Iface) AllowMonitor() error {
	if !validIfaceName(i.Name) {
		return fmt.Errorf("refusing to put %q into monitor mode", i.Name)
	}
	if !i.MonitorOK {
		return fmt.Errorf("refusing to put %s into monitor mode: %s", i.Name, i.Reason)
	}
	return nil
}

func usbDriver(driver string) bool {
	d := strings.ToLower(driver)
	return strings.Contains(d, "mt76x2u") ||
		strings.Contains(d, "mt7921u") ||
		strings.Contains(d, "8812au") ||
		strings.Contains(d, "rtl8812")
}

func validIfaceName(name string) bool {
	if name == "" || len(name) > 15 {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
		default:
			return false
		}
	}
	return true
}
