package engine

import (
	"context"
	"math"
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
	if interval <= 0 {
		interval = sampleInterval
	}

	prev, names := readInterfaceCounters()
	p.SetServerName(formatAdapterNames(names))
	sendPhase(p, PhaseConnected)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	last := time.Now()
	var sessionRx, sessionTx uint64

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			elapsed := now.Sub(last).Seconds()
			last = now
			if elapsed <= 0 {
				continue
			}

			cur, names := readInterfaceCounters()
			if len(names) > 0 {
				p.SetServerName(formatAdapterNames(names))
			}

			var rxDelta, txDelta uint64
			for id, c := range cur {
				base, ok := prev[id]
				if !ok {
					prev[id] = c
					continue
				}
				rxDelta += safeDelta(base.rx, c.rx)
				txDelta += safeDelta(base.tx, c.tx)
				prev[id] = c
			}
			// Drop disappeared interfaces so a re-appearing one re-seeds cleanly.
			for id := range prev {
				if _, ok := cur[id]; !ok {
					delete(prev, id)
				}
			}

			sessionRx += rxDelta
			sessionTx += txDelta

			sendSample(p.Samples, Sample{
				Phase: PhaseDownload,
				Bytes: sessionRx,
				Rate:  float64(rxDelta) / elapsed,
				At:    now,
			})
			sendSample(p.Samples, Sample{
				Phase: PhaseUpload,
				Bytes: sessionTx,
				Rate:  float64(txDelta) / elapsed,
				At:    now,
			})
		}
	}
}

func formatAdapterNames(names []string) string {
	if len(names) == 0 {
		return "no active interfaces"
	}
	return strings.Join(names, ", ")
}

// safeDelta computes c2 - c1, handling 32-bit wraparound (Windows MIB_IFROW)
// and discarding implausible single-tick jumps caused by interface resets.
func safeDelta(c1, c2 uint64) uint64 {
	const resetThreshold = 1 << 30 // 1 GiB in a single tick
	if c2 >= c1 {
		d := c2 - c1
		if d > resetThreshold {
			return 0
		}
		return d
	}
	if c1 <= math.MaxUint32 && c2 <= math.MaxUint32 {
		d := uint64(^uint32(0)-uint32(c1)) + c2 + 1
		if d <= resetThreshold {
			return d
		}
	}
	return 0
}
