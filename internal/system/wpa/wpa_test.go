package wpa

import (
	"net"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseScanResults(t *testing.T) {
	out := "bssid / frequency / signal level / flags / ssid\n" +
		"aa:bb:cc:dd:ee:01\t2437\t-55\t[WPA2-PSK-CCMP][ESS]\tCasa\n" +
		"aa:bb:cc:dd:ee:02\t5180\t-40\t[WPA2-PSK+SAE-CCMP][ESS]\tCasa\n" +
		"aa:bb:cc:dd:ee:03\t2412\t-70\t[ESS]\tCafe\\x20Libre\n" +
		"aa:bb:cc:dd:ee:04\t2412\t-80\t[WPA2-PSK-CCMP][ESS]\t\n" +
		"aa:bb:cc:dd:ee:05\t2462\t-30\t[RSN-SAE-CCMP][ESS]\tSolo3\n" +
		"aa:bb:cc:dd:ee:06\t2462\t-60\t[WPA-PSK-TKIP][WEP]\tViejo\n"
	got := parseScanResults(out)
	want := []Network{
		{SSID: "Casa", Signal: 100, Freq: 5180, Security: "WPA2 WPA3"},
		{SSID: "Cafe Libre", Signal: 60, Freq: 2412, Security: ""},
		{SSID: "Solo3", Signal: 100, Freq: 2462, Security: "WPA3"},
		{SSID: "Viejo", Signal: 80, Freq: 2462, Security: "WPA1 WEP"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestParseNetworkList(t *testing.T) {
	out := "network id / ssid / bssid / flags\n0\tCasa\tany\t[CURRENT]\n1\tOf\\xc3\\xadcina\tany\t[DISABLED]\n2\tCafe\tany\n"
	got := parseNetworkList(out)
	want := []Saved{
		{ID: "0", SSID: "Casa", Enabled: true, Current: true},
		{ID: "1", SSID: "Oficina", Enabled: false},
		{ID: "2", SSID: "Cafe", Enabled: true},
	}
	want[1].SSID = "Of\u00edcina"
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestID(t *testing.T) {
	if got := toID("12"); got != "0000000c" {
		t.Fatalf("toID(12) = %q", got)
	}
	if n, err := fromID("0000000c"); err != nil || n != "12" {
		t.Fatalf("fromID = %q, %v", n, err)
	}
	for _, bad := range []string{"", "c", "-0000001", "zzzzzzzz", "000000000c"} {
		if _, err := fromID(bad); err == nil {
			t.Errorf("fromID(%q) accepted", bad)
		}
	}
}

func TestUnescape(t *testing.T) {
	for in, want := range map[string]string{
		`plain`:       "plain",
		`a\"b\\c`:     `a"b\c`,
		`\xc3\xb1and`: "ñand",
		`tab\there`:   "tab\there",
		`bad\xZZ`:     `bad\xZZ`,
		`end\`:        `end\`,
	} {
		if got := unescape(in); got != want {
			t.Errorf("unescape(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSignalPercent(t *testing.T) {
	for dbm, want := range map[int]int{-100: 0, -110: 0, -75: 50, -50: 100, -20: 100} {
		if got := SignalPercent(dbm); got != want {
			t.Errorf("SignalPercent(%d) = %d, want %d", dbm, got, want)
		}
	}
}

func TestParseKeyValues(t *testing.T) {
	kv := parseKeyValues("bssid=aa:bb\nfreq=2437\nssid=Casa=1\nwpa_state=COMPLETED\n")
	if kv["ssid"] != "Casa=1" || kv["wpa_state"] != "COMPLETED" || kv["freq"] != "2437" {
		t.Fatalf("got %v", kv)
	}
}

func TestRunControlSocket(t *testing.T) {
	ctrlDir = t.TempDir()
	srv, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: filepath.Join(ctrlDir, "wlan0"), Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	go func() {
		buf := make([]byte, 4096)
		for {
			n, from, err := srv.ReadFromUnix(buf)
			if err != nil {
				return
			}
			reply := "FAIL"
			if string(buf[:n]) == "SET_NETWORK 0 key_mgmt WPA-PSK SAE" {
				reply = "OK\n"
			}
			_, _ = srv.WriteToUnix([]byte(reply), from)
		}
	}()

	c := Client{Iface: "wlan0"}
	if out, err := c.run("set_network", "0", "key_mgmt", "WPA-PSK SAE"); err != nil || out != "OK" {
		t.Fatalf("set_network = %q, %v", out, err)
	}
	if _, err := c.run("remove_network", "9"); err == nil {
		t.Fatal("FAIL reply not reported as an error")
	}
}
