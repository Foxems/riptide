//go:build windows

package engine

import (
	"slices"
	"strconv"
	"unsafe"

	"golang.org/x/sys/windows"
)

func readInterfaceCounters() (map[string]ifaceCounters, []string) {
	total := map[string]ifaceCounters{}
	var names []string

	size := uint32(16 * 1024)
	for range 4 {
		buf := make([]byte, size)
		rc := windows.GetAdaptersAddresses(
			windows.AF_UNSPEC,
			windows.GAA_FLAG_SKIP_ANYCAST|windows.GAA_FLAG_SKIP_MULTICAST|windows.GAA_FLAG_SKIP_DNS_SERVER,
			0,
			(*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])),
			&size,
		)
		if rc == windows.ERROR_BUFFER_OVERFLOW {
			continue
		}
		if rc != nil {
			return total, names
		}

		for addr := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])); addr != nil; addr = addr.Next {
			if addr.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK || addr.OperStatus != windows.IfOperStatusUp {
				continue
			}

			var row windows.MibIfRow
			row.Index = addr.IfIndex
			if err := windows.GetIfEntry(&row); err != nil {
				continue
			}

			key := strconv.FormatUint(uint64(addr.IfIndex), 10)
			total[key] = ifaceCounters{
				rx: uint64(row.InOctets),
				tx: uint64(row.OutOctets),
			}
			if name := windows.UTF16PtrToString(addr.FriendlyName); name != "" {
				names = append(names, name)
			}
		}
		slices.Sort(names)
		return total, names
	}
	return total, names
}
