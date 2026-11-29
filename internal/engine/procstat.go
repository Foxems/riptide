package engine

import (
	"context"
	"slices"
)

// ProcUse represents a process currently holding network sockets.
type ProcUse struct {
	Name  string
	Conns int
}

// ActiveProcs returns active processes mapped to their open socket count.
// Best-effort and never errors; returns an empty map when unavailable.
func ActiveProcs() map[string]int {
	return ActiveProcsContext(context.Background())
}

// ActiveProcsContext is the context-aware variant of ActiveProcs.
func ActiveProcsContext(ctx context.Context) map[string]int {
	out := map[string]int{}
	collectActiveProcs(ctx, out)
	return out
}

// SortedProcUses turns a process socket map into a deterministic slice
// ordered by connection count descending, then name ascending.
func SortedProcUses(m map[string]int) []ProcUse {
	out := make([]ProcUse, 0, len(m))
	for name, n := range m {
		out = append(out, ProcUse{Name: name, Conns: n})
	}
	slices.SortFunc(out, func(a, b ProcUse) int {
		if a.Conns != b.Conns {
			return b.Conns - a.Conns
		}
		if a.Name < b.Name {
			return -1
		}
		if a.Name > b.Name {
			return 1
		}
		return 0
	})
	return out
}
