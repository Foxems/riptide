//go:build linux

package engine

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func collectActiveProcs(ctx context.Context, out map[string]int) {
	inodes := map[string]int{}
	for _, path := range []string{"/proc/net/tcp", "/proc/net/tcp6", "/proc/net/udp", "/proc/net/udp6"} {
		collectSocketInodes(ctx, path, inodes)
	}
	if len(inodes) == 0 {
		return
	}

	entries, err := os.ReadDir("/proc")
	if err != nil {
		return
	}
	for _, e := range entries {
		if ctx.Err() != nil {
			return
		}
		if !e.IsDir() {
			continue
		}
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		fdDir := filepath.Join("/proc", e.Name(), "fd")
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			continue
		}
		var count int
		for _, fd := range fds {
			if ctx.Err() != nil {
				return
			}
			target, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
			if err != nil {
				continue
			}
			if !strings.HasPrefix(target, "socket:[") || !strings.HasSuffix(target, "]") {
				continue
			}
			inode := target[len("socket:[") : len(target)-1]
			if n := inodes[inode]; n > 0 {
				count += n
			}
		}
		if count > 0 {
			if name := readComm(e.Name()); name != "" {
				out[name] += count
			}
		}
	}
}

func collectSocketInodes(ctx context.Context, path string, dst map[string]int) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Scan() // column header
	for scanner.Scan() {
		if ctx.Err() != nil {
			return
		}
		fields := strings.Fields(scanner.Text())
		if len(fields) < 10 {
			continue
		}
		inode := fields[9]
		if inode != "" && inode != "0" {
			dst[inode]++
		}
	}
}

func readComm(pid string) string {
	data, err := os.ReadFile(filepath.Join("/proc", pid, "comm"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
