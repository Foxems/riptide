//go:build darwin

package engine

import "testing"

func TestDarwinCounterScope(t *testing.T) {
	const netstat = `Name Mtu Network Address Ipkts Ierrs Ibytes Opkts Oerrs Obytes Coll
en0 1500 <Link#4> aa:bb:cc:dd:ee:ff 10 0 5000000000 12 0 700 0
utun2 1400 <Link#9> 10 0 4900000000 12 0 600 0
bridge0 1500 <Link#10> aa:bb:cc:dd:ee:ff 15 0 200 13 0 90 0
en5* 1500 <Link#11> aa:bb:cc:dd:ee:ff 0 0 5 0 0 6 0`
	for _, tc := range []struct {
		selected, name, key string
		want                ifaceCounters
	}{
		{"", "en0", "<Link#4>", ifaceCounters{5000000000, 700}},
		{"utun2", "utun2", "<Link#9>", ifaceCounters{4900000000, 600}},
	} {
		got, names := parseNetstatDarwin(netstat, tc.selected)
		if len(got) != 1 || got[tc.key] != tc.want || len(names) != 1 || names[0] != tc.name {
			t.Fatalf("scope %q: %v, %v", tc.selected, got, names)
		}
	}
}
