//go:build darwin

package engine

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

func collectActiveProcs(ctx context.Context, out map[string]int) {
	pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	raw, err := exec.CommandContext(pctx, "lsof", "-nP", "-iTCP", "-iUDP", "-sTCP:ESTABLISHED").Output()
	if err != nil {
		raw, err = exec.CommandContext(pctx, "lsof", "-nP", "-i").Output()
		if err != nil {
			return
		}
	}
	for i, line := range strings.Split(string(raw), "\n") {
		if i == 0 {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		name := fields[0]
		if name == "" || name == "COMMAND" {
			continue
		}
		out[name]++
	}
}
