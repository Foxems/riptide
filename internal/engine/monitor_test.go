package engine

import (
	"context"
	"math"
	"testing"
	"time"
)

func TestSafeDelta(t *testing.T) {
	cases := []struct {
		name   string
		c1, c2 uint64
		want   uint64
	}{
		{"normal increase", 1000, 2500, 1500},
		{"no change", 500, 500, 0},
		{"uint32 wraparound", math.MaxUint32 - 99, 50, 150},
		{"implausible jump ignored", 10, (1 << 30) + 100, 0},
		{"64-bit reset ignored", (1 << 40) + 500, 100, 0},
		{"32-bit reset ignored", 5000, 100, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := safeDelta(tc.c1, tc.c2); got != tc.want {
				t.Fatalf("safeDelta(%d, %d) = %d, want %d", tc.c1, tc.c2, got, tc.want)
			}
		})
	}
}

func TestRunMonitorStreamsSamples(t *testing.T) {
	p := NewProgress()
	ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	defer cancel()

	go RunMonitor(ctx, p, 50*time.Millisecond)

	var gotConnected bool
	var samples int
	for {
		select {
		case ph := <-p.Phases:
			if ph == PhaseConnected {
				gotConnected = true
			}
		case <-p.Samples:
			samples++
		case <-ctx.Done():
			if !gotConnected {
				t.Fatal("expected PhaseConnected from RunMonitor")
			}
			if samples == 0 {
				t.Fatal("expected at least one sample from RunMonitor")
			}
			return
		}
	}
}

func TestActiveProcsSmoke(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	procs := ActiveProcsContext(ctx)
	sorted := SortedProcUses(procs)
	for i := 1; i < len(sorted); i++ {
		if sorted[i].Conns > sorted[i-1].Conns {
			t.Fatalf("SortedProcUses not descending at %d: %+v", i, sorted)
		}
	}
}
