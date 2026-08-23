package store

import (
	"sort"
	"strconv"
	"strings"
)

// Use-case refs carry the hierarchy: "1.0" is a top-level story, "1.1" a
// sub-point beneath it, "1.1.1" beneath that, to four segments. The functions
// here turn refs into ordering and depth in one place, so the UI and the PDF
// cannot disagree.

// refSegments normalizes a ref into its numeric path. A single trailing ".0"
// is the top-level spelling ("1.0" ≡ "1") and is stripped. Returns nil when
// any segment is non-numeric -- those refs sort after numeric ones, as text.
func refSegments(ref string) []int {
	parts := strings.Split(strings.TrimSpace(ref), ".")
	segs := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		segs = append(segs, n)
	}
	if len(segs) > 1 && segs[len(segs)-1] == 0 {
		segs = segs[:len(segs)-1]
	}
	return segs
}

func lessSegments(a, b []int) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return len(a) < len(b)
}

// sortAndDepthUseCases orders by ref (numeric segment order, non-numeric refs
// after, position as tiebreak) and assigns Depth as the count of ancestors
// actually present -- "4.5" with no "4.0" stays at depth 0.
func sortAndDepthUseCases(ucs []UseCase) {
	sort.SliceStable(ucs, func(i, j int) bool {
		a, b := refSegments(ucs[i].Ref), refSegments(ucs[j].Ref)
		switch {
		case a == nil && b == nil:
			if ucs[i].Ref != ucs[j].Ref {
				return ucs[i].Ref < ucs[j].Ref
			}
			return ucs[i].Position < ucs[j].Position
		case a == nil:
			return false
		case b == nil:
			return true
		}
		if lessSegments(a, b) {
			return true
		}
		if lessSegments(b, a) {
			return false
		}
		return ucs[i].Position < ucs[j].Position
	})

	// Index the normalized paths that exist.
	exists := make(map[string]bool, len(ucs))
	for _, uc := range ucs {
		if segs := refSegments(uc.Ref); segs != nil {
			exists[joinSegments(segs)] = true
		}
	}
	for i := range ucs {
		segs := refSegments(ucs[i].Ref)
		depth := 0
		// Count contiguous ancestors from the top down; stop at the first gap
		// so indentation never exceeds what is actually on screen above it.
		for k := 1; k < len(segs); k++ {
			if exists[joinSegments(segs[:k])] {
				depth++
			} else {
				break
			}
		}
		ucs[i].Depth = depth
	}
}

func joinSegments(segs []int) string {
	parts := make([]string, len(segs))
	for i, n := range segs {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ".")
}
