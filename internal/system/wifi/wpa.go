package wifi

import (
	"context"

	"github.com/ulm0/argus/internal/system/wpa"
)

// The LinuxKit image's side of the monitor: wpa_supplicant instead of
// NetworkManager, in the shapes the nmcli code returns.

func (m *Monitor) wpa() wpa.Client { return wpa.Client{Iface: m.cfg.OfflineAP.Interface} }

func (m *Monitor) wpaConnectionInfo() ConnectionStatus {
	st, err := m.wpa().Status()
	if err != nil || !st.Connected {
		return ConnectionStatus{}
	}
	return ConnectionStatus{Connected: true, SSID: st.SSID, Signal: st.Signal, BSSID: st.BSSID, Frequency: st.Freq}
}

func (m *Monitor) wpaScan(ctx context.Context, rescan bool) ([]Network, error) {
	found, err := m.wpa().Scan(ctx, rescan)
	if err != nil {
		return nil, err
	}
	nets := make([]Network, 0, len(found))
	for _, n := range found {
		nets = append(nets, Network{SSID: n.SSID, Signal: n.Signal, Security: n.Security})
	}
	return nets, nil
}
