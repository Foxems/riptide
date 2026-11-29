//go:build linux

package engine

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestLinuxCounterScope(t *testing.T) {
	root := t.TempDir()
	for i, iface := range []string{"eth0", "tun0", "lo"} {
		path := filepath.Join(root, iface)
		if err := os.MkdirAll(filepath.Join(path, "statistics"), 0700); err != nil {
			t.Fatal(err)
		}
		for name, value := range map[string]string{"ifindex": strconv.Itoa(i + 1), "operstate": "up", "statistics/rx_bytes": "700", "statistics/tx_bytes": "500"} {
			if err := os.WriteFile(filepath.Join(path, name), []byte(value), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.Mkdir(filepath.Join(root, "eth0", "device"), 0700); err != nil {
		t.Fatal(err)
	}
	for i, selected := range []string{"", "tun0", "lo"} {
		counters, names := readLinuxCounters(root, selected)
		want := selected
		if want == "" {
			want = "eth0"
		}
		if len(names) != 1 || names[0] != want || counters[strconv.Itoa(i+1)].rx != 700 {
			t.Fatalf("scope %q: %v %v", selected, counters, names)
		}
	}
}
