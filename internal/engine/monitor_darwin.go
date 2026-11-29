//go:build darwin

package engine

import (
	"context"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

func readInterfaceCounters() (map[string]ifaceCounters, []string) {
	total := map[string]ifaceCounters{}
	var names []string

	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()

	out, err := exec.CommandContext(ctx, "netstat", "-ib", "-n").Output()
	if err != nil {
		return total, names
	}

	return parseNetstatDarwin(string(out))
}

// parseNetstatDarwin extracts per-interface <Link#...> rx/tx byte counters.
func parseNetstatDarwin(raw string) (map[string]ifaceCounters, []string) {
	total := map[string]ifaceCounters{}
	var names []string

	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		// <Link#> rows have 11+ fields:
		// [0]Name [1]Mtu [2]<Link#N> [3]Address [4]Ipkts [5]Ierrs [6]Ibytes [7]Opkts [8]Oerrs [9]Obytes [10]Coll
		// Some interfaces omit [3]Address (e.g. utun0), shifting columns left by 1.
		if len(fields) < 10 || !strings.HasPrefix(fields[2], "<Link#") {
			continue
		}

		iface := strings.TrimSuffix(fields[0], "*")
		if iface == "lo0" || strings.HasPrefix(iface, "lo") {
			continue
		}

		var ibStr, obStr string
		if len(fields) >= 11 {
			ibStr, obStr = fields[6], fields[9]
		} else {
			ibStr, obStr = fields[5], fields[8]
		}

		ibytes, err1 := strconv.ParseUint(ibStr, 10, 64)
		obytes, err2 := strconv.ParseUint(obStr, 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		if _, seen := total[iface]; !seen {
			names = append(names, iface)
		}
		total[iface] = ifaceCounters{rx: ibytes, tx: obytes}
	}

	slices.Sort(names)
	return total, names
}
