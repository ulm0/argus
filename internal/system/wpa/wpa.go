// Package wpa drives wpa_supplicant over its control socket. The LinuxKit image
// has no NetworkManager: wpa_supplicant runs as its own service with its control
// directory shared with Argus (update_config=1, so save_config persists), and
// dhcpcd gives the interface its address.
package wpa

import (
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Client talks to the wpa_supplicant that manages one interface.
type Client struct{ Iface string }

// Status is the interface's association.
type Status struct {
	Connected bool
	SSID      string
	BSSID     string
	Freq      int // MHz
	Signal    int // 0-100, NetworkManager's scale
}

// Network is one SSID seen by a scan, at its strongest signal.
type Network struct {
	SSID     string
	Signal   int // 0-100
	Freq     int // MHz
	Security string
}

// Saved is a network in wpa_supplicant's configuration. ID is the network id as
// 8 hex digits, so it fits where NetworkManager's UUIDs went.
type Saved struct {
	ID       string
	SSID     string
	Enabled  bool
	Priority int
	Current  bool
}

// ctrlDir is wpa_supplicant's ctrl_interface directory.
var ctrlDir = "/var/run/wpa_supplicant"

var reqSeq atomic.Uint64

// run sends one command to the interface's control socket, as wpa_cli does:
// the command name in upper case, its arguments after it, separated by spaces.
// The reply comes back to an abstract socket of our own, so nothing is left
// on disk; wpa_supplicant shares the host's network namespace with Argus.
func (c Client) run(args ...string) (string, error) {
	cmd := strings.ToUpper(args[0])
	req := strings.Join(append([]string{cmd}, args[1:]...), " ")
	local := &net.UnixAddr{Name: fmt.Sprintf("@argus-wpa-%d-%d", os.Getpid(), reqSeq.Add(1)), Net: "unixgram"}
	remote := &net.UnixAddr{Name: filepath.Join(ctrlDir, c.Iface), Net: "unixgram"}
	conn, err := net.DialUnix("unixgram", local, remote)
	if err != nil {
		return "", fmt.Errorf("wpa_supplicant %s: %w", cmd, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second)) // wpa_ctrl's own timeout
	if _, err := conn.Write([]byte(req)); err != nil {
		return "", fmt.Errorf("wpa_supplicant %s: %w", cmd, err)
	}
	buf := make([]byte, 64*1024) // a datagram reply arrives whole or truncated
	n, err := conn.Read(buf)
	if err != nil {
		return "", fmt.Errorf("wpa_supplicant %s: %w", cmd, err)
	}
	s := strings.TrimSpace(string(buf[:n]))
	if s == "FAIL" || strings.HasPrefix(s, "FAIL-") || s == "UNKNOWN COMMAND" {
		return s, fmt.Errorf("wpa_supplicant %s: %s", cmd, s)
	}
	return s, nil
}

// Reconnect asks for a fresh scan and a reconnection to the best saved network.
func (c Client) Reconnect() {
	_, _ = c.run("scan")
	_, _ = c.run("reconnect")
}

func (c Client) Status() (Status, error) {
	out, err := c.run("status")
	if err != nil {
		return Status{}, err
	}
	st := parseKeyValues(out)
	if st["wpa_state"] != "COMPLETED" {
		return Status{}, nil
	}
	s := Status{Connected: true, SSID: unescape(st["ssid"]), BSSID: st["bssid"]}
	s.Freq, _ = strconv.Atoi(st["freq"])
	if poll, err := c.run("signal_poll"); err == nil {
		if rssi, err := strconv.Atoi(parseKeyValues(poll)["RSSI"]); err == nil {
			s.Signal = SignalPercent(rssi)
		}
	}
	return s, nil
}

// Scan returns the last scan's networks, after a new scan when rescan is set.
func (c Client) Scan(ctx context.Context, rescan bool) ([]Network, error) {
	if rescan {
		_, _ = c.run("scan")
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
	out, err := c.run("scan_results")
	if err != nil {
		return nil, err
	}
	return parseScanResults(out), nil
}

// Saved lists the configured networks with their priority.
func (c Client) Saved() ([]Saved, error) {
	out, err := c.run("list_networks")
	if err != nil {
		return nil, err
	}
	nets := parseNetworkList(out)
	for i := range nets {
		if p, err := c.run("get_network", nets[i].ID, "priority"); err == nil {
			nets[i].Priority, _ = strconv.Atoi(p)
		}
		nets[i].ID = toID(nets[i].ID)
	}
	return nets, nil
}

// SetCredentials saves the network (or updates it, matched by SSID), makes it
// the one preferred (the highest priority) and reassociates. The other saved
// networks stay enabled, so the box still joins them when this one is away.
func (c Client) SetCredentials(ssid, password string) error {
	if ssid == "" || len(ssid) > 32 {
		return fmt.Errorf("SSID must be 1 to 32 bytes")
	}
	if password != "" && (len(password) < 8 || len(password) > 63) {
		return fmt.Errorf("password must be 8 to 63 characters")
	}
	for _, r := range password {
		if r < 0x20 || r > 0x7e {
			return fmt.Errorf("password must be printable ASCII")
		}
	}

	saved, err := c.Saved()
	if err != nil {
		return err
	}
	id, maxPrio := "", 0
	for _, n := range saved {
		if n.SSID == ssid {
			id, _ = fromID(n.ID)
		}
		maxPrio = max(maxPrio, n.Priority)
	}
	if id == "" {
		if id, err = c.run("add_network"); err != nil {
			return err
		}
	}

	// The SSID goes in as hex, so no byte of it needs quoting; the PSK as a
	// quoted passphrase (wpa_supplicant reads it up to the last quote).
	sets := [][]string{{"ssid", hex.EncodeToString([]byte(ssid))}}
	if password == "" {
		sets = append(sets, []string{"key_mgmt", "NONE"})
	} else {
		sets = append(sets, []string{"key_mgmt", "WPA-PSK SAE"}, []string{"psk", `"` + password + `"`})
	}
	sets = append(sets, []string{"priority", strconv.Itoa(maxPrio + 1)})
	for _, kv := range sets {
		if _, err := c.run("set_network", id, kv[0], kv[1]); err != nil {
			return err
		}
	}
	for _, cmd := range [][]string{{"enable_network", id}, {"save_config"}, {"reassociate"}} {
		if _, err := c.run(cmd...); err != nil {
			return err
		}
	}
	return nil
}

// Forget removes a saved network.
func (c Client) Forget(id string) error {
	n, err := fromID(id)
	if err != nil {
		return err
	}
	if _, err := c.run("remove_network", n); err != nil {
		return err
	}
	_, err = c.run("save_config")
	return err
}

// SetEnabled turns auto-join of a saved network on or off.
func (c Client) SetEnabled(id string, enabled bool) error {
	n, err := fromID(id)
	if err != nil {
		return err
	}
	cmd := "disable_network"
	if enabled {
		cmd = "enable_network"
	}
	if _, err := c.run(cmd, n); err != nil {
		return err
	}
	_, err = c.run("save_config")
	return err
}

func toID(n string) string {
	v, _ := strconv.Atoi(n)
	return fmt.Sprintf("%08x", v)
}

func fromID(id string) (string, error) {
	v, err := strconv.ParseUint(id, 16, 31)
	if err != nil || len(id) != 8 {
		return "", fmt.Errorf("invalid network id")
	}
	return strconv.FormatUint(v, 10), nil
}

func parseKeyValues(s string) map[string]string {
	kv := map[string]string{}
	for _, line := range strings.Split(s, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			kv[k] = v
		}
	}
	return kv
}

// parseNetworkList reads `list_networks`: a header, then
// "id<TAB>ssid<TAB>bssid<TAB>flags" rows. IDs stay wpa_supplicant's numbers.
func parseNetworkList(s string) []Saved {
	var nets []Saved
	for _, line := range strings.Split(s, "\n") {
		f := strings.Split(line, "\t")
		if len(f) < 2 {
			continue
		}
		if _, err := strconv.Atoi(f[0]); err != nil {
			continue // the header
		}
		flags := ""
		if len(f) > 3 {
			flags = f[3]
		}
		nets = append(nets, Saved{
			ID:      f[0],
			SSID:    unescape(f[1]),
			Enabled: !strings.Contains(flags, "[DISABLED]"),
			Current: strings.Contains(flags, "[CURRENT]"),
		})
	}
	return nets
}

// parseScanResults reads `scan_results`: a header, then
// "bssid<TAB>freq<TAB>signal dBm<TAB>flags<TAB>ssid" rows. Hidden networks are
// skipped and each SSID is kept once, at its strongest signal.
func parseScanResults(s string) []Network {
	var nets []Network
	at := map[string]int{}
	for _, line := range strings.Split(s, "\n") {
		f := strings.Split(line, "\t")
		if len(f) < 5 {
			continue
		}
		dbm, err := strconv.Atoi(f[2])
		if err != nil {
			continue // the header
		}
		ssid := unescape(f[4])
		if ssid == "" {
			continue
		}
		freq, _ := strconv.Atoi(f[1])
		n := Network{SSID: ssid, Signal: SignalPercent(dbm), Freq: freq, Security: securityFromFlags(f[3])}
		if i, ok := at[ssid]; ok {
			if n.Signal > nets[i].Signal {
				nets[i] = n
			}
			continue
		}
		at[ssid] = len(nets)
		nets = append(nets, n)
	}
	return nets
}

// securityFromFlags turns scan flags like "[WPA2-PSK-CCMP][ESS]" into the words
// nmcli's SECURITY column uses ("WPA2", "WPA2 WPA3", "" for an open network).
func securityFromFlags(flags string) string {
	var out []string
	add := func(w string) {
		for _, x := range out {
			if x == w {
				return
			}
		}
		out = append(out, w)
	}
	for _, f := range strings.Fields(strings.NewReplacer("[", " ", "]", " ").Replace(flags)) {
		switch {
		case strings.HasPrefix(f, "WEP"):
			add("WEP")
		case strings.HasPrefix(f, "WPA-"):
			add("WPA1")
		case strings.HasPrefix(f, "WPA2-"), strings.HasPrefix(f, "RSN-"):
			if strings.Contains(f, "PSK") || strings.Contains(f, "EAP") {
				add("WPA2")
			}
			if strings.Contains(f, "SAE") {
				add("WPA3")
			}
		}
	}
	return strings.Join(out, " ")
}

// SignalPercent maps dBm to NetworkManager's 0-100 quality scale.
func SignalPercent(dbm int) int {
	return min(max(2*(dbm+100), 0), 100)
}

// unescape undoes wpa_supplicant's printf_encode of SSIDs: \\ \" \e \n \r \t
// and \xNN.
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'e':
			b.WriteByte(0x1b)
		case 'x':
			if i+2 < len(s) {
				if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
					b.WriteByte(byte(v))
					i += 2
					continue
				}
			}
			b.WriteString(`\x`)
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}
