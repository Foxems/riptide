//go:build windows

package engine

import (
	"context"
	"syscall"
	"unsafe"
)

var (
	modIphlpapi = syscall.NewLazyDLL("iphlpapi.dll")
	procGetTcp  = modIphlpapi.NewProc("GetExtendedTcpTable")
	procGetUdp  = modIphlpapi.NewProc("GetExtendedUdpTable")

	modKernel32                    = syscall.NewLazyDLL("kernel32.dll")
	procQueryFullProcessImageNameW = modKernel32.NewProc("QueryFullProcessImageNameW")
)

const (
	afInet              = 2
	afInet6             = 23
	tcpTableOwnerPidAll = 5
	udpTableOwnerPid    = 1

	errInsufficientBuffer = 122
	procQueryLimitedInfo  = 0x1000
)

type mibTCPRowOwnerPID struct {
	dwState      uint32
	dwLocalAddr  uint32
	dwLocalPort  uint32
	dwRemoteAddr uint32
	dwRemotePort uint32
	dwOwningPid  uint32
}

type mibTCP6RowOwnerPID struct {
	ucLocalAddr     [16]byte
	dwLocalScopeId  uint32
	dwLocalPort     uint32
	ucRemoteAddr    [16]byte
	dwRemoteScopeId uint32
	dwRemotePort    uint32
	dwState         uint32
	dwOwningPid     uint32
}

type mibUDPRowOwnerPID struct {
	dwLocalAddr uint32
	dwLocalPort uint32
	dwOwningPid uint32
}

type mibUDP6RowOwnerPID struct {
	ucLocalAddr    [16]byte
	dwLocalScopeId uint32
	dwLocalPort    uint32
	dwOwningPid    uint32
}

func collectActiveProcs(ctx context.Context, out map[string]int) {
	pidCache := map[uint32]string{}

	collectTable(ctx, procGetTcp, afInet, tcpTableOwnerPidAll, unsafe.Sizeof(mibTCPRowOwnerPID{}), func(ptr unsafe.Pointer) uint32 {
		return (*mibTCPRowOwnerPID)(ptr).dwOwningPid
	}, out, pidCache)

	collectTable(ctx, procGetTcp, afInet6, tcpTableOwnerPidAll, unsafe.Sizeof(mibTCP6RowOwnerPID{}), func(ptr unsafe.Pointer) uint32 {
		return (*mibTCP6RowOwnerPID)(ptr).dwOwningPid
	}, out, pidCache)

	collectTable(ctx, procGetUdp, afInet, udpTableOwnerPid, unsafe.Sizeof(mibUDPRowOwnerPID{}), func(ptr unsafe.Pointer) uint32 {
		return (*mibUDPRowOwnerPID)(ptr).dwOwningPid
	}, out, pidCache)

	collectTable(ctx, procGetUdp, afInet6, udpTableOwnerPid, unsafe.Sizeof(mibUDP6RowOwnerPID{}), func(ptr unsafe.Pointer) uint32 {
		return (*mibUDP6RowOwnerPID)(ptr).dwOwningPid
	}, out, pidCache)
}

func collectTable(
	ctx context.Context,
	proc *syscall.LazyProc,
	af uint32,
	tableClass uint32,
	rowSize uintptr,
	pidOf func(unsafe.Pointer) uint32,
	out map[string]int,
	cache map[uint32]string,
) {
	size := uint32(16 * 1024)
	var buf []byte
	for range 3 {
		if ctx.Err() != nil {
			return
		}
		buf = make([]byte, size)
		r, _, _ := proc.Call(
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(unsafe.Pointer(&size)),
			0, // unsorted
			uintptr(af),
			uintptr(tableClass),
			0,
		)
		if r == 0 {
			break
		}
		if r != errInsufficientBuffer {
			return
		}
	}
	if len(buf) < 4 {
		return
	}

	numEntries := int(*(*uint32)(unsafe.Pointer(&buf[0])))
	const headerSize = unsafe.Sizeof(uint32(0))
	if numEntries <= 0 || uintptr(len(buf)) < headerSize+uintptr(numEntries)*rowSize {
		return
	}

	base := unsafe.Add(unsafe.Pointer(&buf[0]), headerSize)
	for i := range numEntries {
		if ctx.Err() != nil {
			return
		}
		pid := pidOf(unsafe.Add(base, uintptr(i)*rowSize))
		if pid == 0 || pid == 4 {
			continue
		}
		name, ok := cache[pid]
		if !ok {
			name = processName(pid)
			cache[pid] = name
		}
		if name != "" {
			out[name]++
		}
	}
}

func processName(pid uint32) string {
	h, err := syscall.OpenProcess(procQueryLimitedInfo, false, pid)
	if err != nil {
		return ""
	}
	defer syscall.CloseHandle(h)

	buf := make([]uint16, 260)
	length := uint32(len(buf))
	r, _, _ := procQueryFullProcessImageNameW.Call(
		uintptr(h),
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&length)),
	)
	if r == 0 || length == 0 {
		return ""
	}
	path := syscall.UTF16ToString(buf[:length])
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '\\' {
			return path[i+1:]
		}
	}
	return path
}
