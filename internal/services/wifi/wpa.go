package wifi

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/ulm0/argus/internal/system/wpa"
)

// The LinuxKit image's side of this service: wpa_supplicant instead of
// NetworkManager and wireless-tools, in the same shapes.

func (m *Monitor) wpa() wpa.Client {
	iface := m.cfg.OfflineAP.Interface
	if iface == "" {
		iface = "wlan0"
	}
	return wpa.Client{Iface: iface}
}

func (m *Monitor) wpaCurrent() Connection {
	c := m.wpa()
	st, err := c.Status()
	if err != nil || !st.Connected {
		return Connection{}
	}
	conn := Connection{Connected: true, SSID: st.SSID, Signal: st.Signal}
	if st.Freq > 0 {
		conn.Frequency = fmt.Sprintf("%.3g GHz", float64(st.Freq)/1000)
	}
	if ifc, err := net.InterfaceByName(c.Iface); err == nil {
		if addrs, err := ifc.Addrs(); err == nil {
			for _, a := range addrs {
				if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
					conn.IP = ipn.IP.String()
					break
				}
			}
		}
	}
	return conn
}

func (m *Monitor) wpaScan() ([]Network, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c := m.wpa()
	found, err := c.Scan(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("wifi scan failed: %w", err)
	}
	cur, _ := c.Status()
	nets := make([]Network, 0, len(found))
	for _, n := range found {
		nets = append(nets, Network{
			SSID:      n.SSID,
			Signal:    n.Signal,
			Frequency: fmt.Sprintf("%d MHz", n.Freq),
			Security:  n.Security,
			InUse:     cur.Connected && cur.SSID == n.SSID,
		})
	}
	return nets, nil
}

func (m *Monitor) wpaSaved() ([]SavedNetwork, error) {
	saved, err := m.wpa().Saved()
	if err != nil {
		return nil, fmt.Errorf("list saved networks: %w", err)
	}
	nets := make([]SavedNetwork, 0, len(saved))
	for _, s := range saved {
		nets = append(nets, SavedNetwork{Name: s.SSID, UUID: s.ID, AutoConnect: s.Enabled, Priority: s.Priority, Active: s.Current})
	}
	return nets, nil
}
