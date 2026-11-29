//go:build linux

package engine

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func readInterfaceCounters(_ context.Context) (map[string]ifaceCounters, []string) {
	return readLinuxCounters("/sys/class/net", os.Getenv("RIPTIDE_INTERFACE"))
}

func readLinuxCounters(root, selected string) (map[string]ifaceCounters, []string) {
	total := map[string]ifaceCounters{}
	var names []string
	entries, err := os.ReadDir(root)
	if err != nil {
		return total, names
	}
	for _, e := range entries {
		iface := e.Name()
		if selected != "" {
			if iface != selected {
				continue
			}
		} else if _, err := os.Stat(filepath.Join(root, iface, "device")); err != nil || iface == "lo" {
			// Avoid counting stacked tunnel, bridge and VLAN devices twice.
			continue
		}
		operstate, err := os.ReadFile(filepath.Join(root, iface, "operstate"))
		if err != nil {
			continue
		}
		state := strings.TrimSpace(string(operstate))
		// Virtual interfaces like tun/wg often report "unknown" while active.
		if state != "up" && state != "unknown" {
			continue
		}

		rx, err := readSysfsUint64(filepath.Join(root, iface, "statistics", "rx_bytes"))
		if err != nil {
			continue
		}
		tx, err := readSysfsUint64(filepath.Join(root, iface, "statistics", "tx_bytes"))
		if err != nil {
			continue
		}
		if selected == "" && state == "unknown" && rx == 0 && tx == 0 {
			continue
		}
		index, err := readSysfsUint64(filepath.Join(root, iface, "ifindex"))
		if err != nil {
			continue
		}
		total[strconv.FormatUint(index, 10)] = ifaceCounters{rx: rx, tx: tx}
		names = append(names, iface)
	}
	slices.Sort(names)
	return total, names
}

func readSysfsUint64(path string) (uint64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
}
