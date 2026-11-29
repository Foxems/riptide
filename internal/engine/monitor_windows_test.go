//go:build windows

package engine

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsCounterScope(t *testing.T) {
	rows := []windows.MibIfRow2{
		{InterfaceLuid: 31, OperStatus: windows.IfOperStatusUp, InterfaceAndOperStatusFlags: 1, InOctets: 1<<35 + 7},
		{InterfaceLuid: 32, OperStatus: windows.IfOperStatusUp, OutOctets: 1<<36 + 9},
	}
	for i, alias := range []string{"Wi-Fi", "My VPN"} {
		s, err := windows.UTF16FromString(alias)
		if err != nil {
			t.Fatal(err)
		}
		copy(rows[i].Alias[:], s)
	}
	for _, tc := range []struct {
		selected, name, key string
		want                ifaceCounters
	}{
		{"", "Wi-Fi", "31", ifaceCounters{rx: 1<<35 + 7}},
		{"My VPN", "My VPN", "32", ifaceCounters{tx: 1<<36 + 9}},
	} {
		got, names := windowsCounters(rows, tc.selected)
		if len(got) != 1 || got[tc.key] != tc.want || len(names) != 1 || names[0] != tc.name {
			t.Fatalf("scope %q: %v, %v", tc.selected, got, names)
		}
	}
}
