//go:build windows

package engine

import (
	"context"
	"os"
	"slices"
	"strconv"
	"unsafe"

	"golang.org/x/sys/windows"
)

func readInterfaceCounters(ctx context.Context) (map[string]ifaceCounters, []string) {
	var table *windows.MibIfTable2
	if ctx.Err() != nil || windows.GetIfTable2Ex(windows.MibIfTableNormal, &table) != nil {
		return nil, nil
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	rows := unsafe.Slice(&table.Table[0], table.NumEntries)
	return windowsCounters(rows, os.Getenv("RIPTIDE_INTERFACE"))
}

func windowsCounters(rows []windows.MibIfRow2, selected string) (map[string]ifaceCounters, []string) {
	const hardwareInterface = 1 // first bit of MIB_IF_ROW2.InterfaceAndOperStatusFlags
	total := map[string]ifaceCounters{}
	var names []string
	for i := range rows {
		row := &rows[i]
		if row.OperStatus != windows.IfOperStatusUp {
			continue
		}
		key := strconv.FormatUint(row.InterfaceLuid, 10)
		name := windows.UTF16ToString(row.Alias[:])
		if name == "" {
			name = "if " + key
		}
		if selected != "" {
			if selected != name {
				continue
			}
		} else if row.Type == windows.IF_TYPE_SOFTWARE_LOOPBACK || row.InterfaceAndOperStatusFlags&hardwareInterface == 0 {
			continue
		}
		total[key] = ifaceCounters{rx: row.InOctets, tx: row.OutOctets}
		names = append(names, name)
	}
	slices.Sort(names)
	return total, names
}
