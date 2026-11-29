package engine

import (
	"context"
	"strings"
	"time"
)

type ifaceCounters struct {
	rx uint64
	tx uint64
}

// RunMonitor streams live OS network interface throughput without generating
// any traffic. Cumulative session rx/tx bytes are reported in Sample.Bytes.
func RunMonitor(ctx context.Context, p *Progress, interval time.Duration) {
	runMonitor(ctx, p, interval, readInterfaceCounters)
}

func runMonitor(ctx context.Context, p *Progress, interval time.Duration, read func(context.Context) (map[string]ifaceCounters, []string)) {
	if interval <= 0 {
		interval = sampleInterval
	}

	if ctx.Err() != nil {
		return
	}
	prev, names := read(ctx)
	p.SetServerName(formatAdapterNames(names, len(prev)))
	sendPhase(p, PhaseConnected)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	last := time.Now()
	var sessionRx, sessionTx uint64

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cur, names := read(ctx)
			now := time.Now()
			elapsed := now.Sub(last).Seconds()
			last = now
			if elapsed <= 0 {
				continue
			}

			p.SetServerName(formatAdapterNames(names, len(cur)))

			var rxDelta, txDelta uint64
			for id, c := range cur {
				base, ok := prev[id]
				if !ok {
					continue
				}
				rxDelta += safeDelta(base.rx, c.rx)
				txDelta += safeDelta(base.tx, c.tx)
			}
			// Disappeared interfaces, including an unavailable snapshot,
			// reseed rather than producing a jump when they return.
			prev = cur

			sessionRx += rxDelta
			sessionTx += txDelta

			sendSample(p.Samples, Sample{
				Phase:       PhaseDownload,
				Bytes:       sessionRx,
				Rate:        float64(rxDelta) / elapsed,
				Unavailable: len(cur) == 0,
				At:          now,
			})
			sendSample(p.Samples, Sample{
				Phase:       PhaseUpload,
				Bytes:       sessionTx,
				Rate:        float64(txDelta) / elapsed,
				Unavailable: len(cur) == 0,
				At:          now,
			})
		}
	}
}

func formatAdapterNames(names []string, count int) string {
	if count == 0 {
		return "interface counters unavailable"
	}
	if s := cleanLabel(strings.Join(names, ", ")); strings.TrimSpace(s) != "" {
		return s
	}
	return "unnamed network interface"
}

// All providers read 64-bit octets. A decrease is a reset, not a wrap.
func safeDelta(c1, c2 uint64) uint64 {
	if c2 >= c1 {
		return c2 - c1
	}
	return 0
}
