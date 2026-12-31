package jsondiff

import (
	"encoding/json"
	"reflect"
)

// Diff is the slice of [Delta] values describing differences between two decoded
// JSON objects or arrays. An empty Diff means the inputs are equal.
//
// Diff retains input values. Treat inputs and deltas as immutable, including
// during formatting and on-demand similarity scoring.
type Diff []Delta

// CompareObjects compares two decoded JSON objects and returns a non-nil [Diff]
// (empty when equal). Deltas are emitted in deterministic sorted key order:
// changes and deletions in sorted left-key order, followed by additions in sorted
// right-key order. Nested array matching runs under a shared deterministic work
// budget and falls back to coarser positional matching if exhausted.
//
// Use [CompareObjectsContext] when comparison must respect cancellation or a
// deadline.
func CompareObjects(left, right map[string]any) Diff {
	return compareObjects(newState(), left, right)
}
func compareObjects(s *diffState, left, right map[string]any) Diff {
	deltas := make([]Delta, 0)

	names := s.sortedKeys(left) // stabilize delta order
	for _, name := range names {
		s.tick()
		if rightValue, ok := right[name]; ok {
			same, delta := compareValues(s, Name(name), left[name], rightValue)
			if !same {
				deltas = append(deltas, delta)
			}
		} else {
			deltas = append(deltas, NewDeleted(Name(name), left[name]))
		}
	}

	names = s.sortedKeys(right) // stabilize delta order
	for _, name := range names {
		s.tick()
		if _, ok := left[name]; !ok {
			deltas = append(deltas, NewAdded(Name(name), right[name]))
		}
	}

	return deltas
}

func compareValues(s *diffState, position Position, left, right any) (same bool, delta Delta) {
	s.tick()
	if reflect.TypeOf(left) != reflect.TypeOf(right) {
		return false, NewModified(position, left, right)
	}

	switch left.(type) {
	case map[string]any:
		l := left.(map[string]any)
		childDeltas := compareObjects(s, l, right.(map[string]any))
		if len(childDeltas) > 0 {
			return false, NewObject(position, childDeltas)
		}

	case []any:
		l := left.([]any)
		childDeltas := compareArrays(s, l, right.([]any))

		if len(childDeltas) > 0 {
			return false, NewArray(position, childDeltas)
		}

	default:
		if !jsonEqual(s, left, right) {
			return false, NewModified(position, left, right)
		}
	}

	return true, nil
}

const defaultBudget = 4_000_000

type diffState struct {
	progress
	budget int64
}

func newState() *diffState { return &diffState{budget: defaultBudget} }
func (s *diffState) spend(n int64) bool {
	s.tick()
	if n > s.budget {
		s.budget = 0
		return false
	}
	s.budget -= n
	return true
}

// Price entire subtrees independently of equality. A failed match can visit
// keys in any order without changing how much budget remains.
func weight(s *diffState, v any, limit int64) int64 {
	s.tick()
	n := int64(1)
	switch x := v.(type) {
	case json.Number:
		n += int64(len(x))
	case string:
		n += int64(len(x))
	case []any:
		for _, child := range x {
			if n > limit {
				break
			}
			n += weight(s, child, limit-n)
		}
	case map[string]any:
		for k, child := range x {
			if n > limit {
				break
			}
			n += int64(len(k)) + weight(s, child, limit-n)
		}
	}
	return min(n, limit+1)
}
func jsonEqual(s *diffState, a, b any) bool {
	s.tick()
	switch x := a.(type) {
	case string:
		y, ok := b.(string)
		if !ok || len(x) != len(y) {
			return false
		}
		if s.ctx != nil {
			for len(x) > 1024 {
				s.check()
				if x[:1024] != y[:1024] {
					return false
				}
				x, y = x[1024:], y[1024:]
			}
		}
		return x == y
	case nil, bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return a == b
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i, v := range x {
			if !jsonEqual(s, v, y[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			w, ok := y[k]
			if !ok || !jsonEqual(s, v, w) {
				return false
			}
		}
		return true
	default:
		return reflect.DeepEqual(a, b)
	}
}

type candidate struct {
	index, gap, id int
	value          any
	cost           int64
}

// CompareArrays compares two decoded JSON arrays and returns a non-nil [Diff]
// (empty when equal). Matching uses linear-space LCS, move detection, and
// similarity alignment under a shared deterministic work budget, falling back to
// coarser positional matching on huge inputs if the budget is exhausted.
//
// Use [CompareArraysContext] when comparison must respect cancellation or a
// deadline.
func CompareArrays(left, right []any) Diff {
	if len(left) == 0 && len(right) == 0 {
		return Diff{}
	}
	return compareRootArrays(newState(), left, right)
}
func compareRootArrays(s *diffState, a, b []any) Diff {
	if len(a) == 1 && len(b) == 1 && jsonEqual(s, a[0], b[0]) {
		return Diff{}
	}
	return compareArrayRange(s, a, b, true)
}

// Equal subtrees are skipped for good. Only failed container probes
// can repeat on descent, so charge their full left weight regardless of
// where map iteration found the mismatch.
func trimEqual(s *diffState, a, b any) bool {
	if jsonEqual(s, a, b) {
		return true
	}
	switch a.(type) {
	case []any, map[string]any:
		if reflect.TypeOf(a) == reflect.TypeOf(b) {
			s.spend(weight(s, a, s.budget))
		}
	}
	return false
}
func compareArrays(s *diffState, a, b []any) Diff {
	return compareArrayRange(s, a, b, false)
}
func compareArrayRange(s *diffState, a, b []any, root bool) Diff {
	out := Diff{}
	if len(a) == 1 && len(b) == 1 {
		same, d := compareValues(s, Index(0), a[0], b[0])
		s.tick()
		if !same {
			out = append(out, d)
		}
		return out
	}
	// At the root each trim visits disjoint subtrees only once.
	equal := trimEqual
	if root {
		equal = jsonEqual
	}
	start := 0
	for start < min(len(a), len(b)) && s.budget > 0 && equal(s, a[start], b[start]) {
		start++
	}
	for start < min(len(a), len(b)) && s.budget > 0 && equal(s, a[len(a)-1], b[len(b)-1]) {
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	if s.budget == 0 || start == min(len(a), len(b)) || len(a) == start+1 && len(b) == start+1 {
		return positional(s, out, a, b, start)
	}
	wa, wb := canonical(s, a[start:], b[start:])
	if s.budget == 0 {
		return positional(s, out, a, b, start)
	}
	pairs := lcsIndexPairs(s, len(wa), len(wb), func(i, j int) (int64, bool) { return 1, wa[i].id == wb[j].id })
	collect := func(v []any, w []element, left bool) []candidate {
		var c []candidate
		gap := 0
		for i, e := range w {
			s.tick()
			if gap < len(pairs) && ((left && pairs[gap].Left == i) || (!left && pairs[gap].Right == i)) {
				gap++
				continue
			}
			c = append(c, candidate{i + start, gap, e.id, v[i+start], e.cost})
		}
		return c
	}
	l, r := collect(a, wa, true), collect(b, wb, false)
	out, l, r = maybeMoved(s, out, l, r)
	for gap := 0; gap <= len(pairs); gap++ {
		s.tick()
		i, j := 0, 0
		for i < len(l) && l[i].gap == gap {
			s.tick()
			i++
		}
		for j < len(r) && r[j].gap == gap {
			s.tick()
			j++
		}
		out = pairGap(s, out, l[:i], r[:j])
		l, r = l[i:], r[j:]
	}
	return out
}
func positional(s *diffState, out Diff, a, b []any, start int) Diff {
	for i := start; i < max(len(a), len(b)); i++ {
		s.tick()
		switch {
		case i >= len(a):
			out = append(out, NewAdded(Index(i), b[i]))
		case i >= len(b):
			out = append(out, NewDeleted(Index(i), a[i]))
		default:
			if same, d := compareValues(s, Index(i), a[i], b[i]); !same {
				out = append(out, d)
			}
		}
	}
	return out
}
func pairGap(s *diffState, out Diff, l, r []candidate) Diff {
	short, long := l, r
	flip := len(l) > len(r)
	if flip {
		short, long = r, l
	}
	m, n := len(short), len(long)
	var match []int
	if m > 0 && m < n && s.budget > 0 {
		var a, b int64
		for _, x := range short {
			s.tick()
			a += x.cost
		}
		for _, y := range long {
			s.tick()
			b += y.cost
		}
		width := int64(n - m + 1)
		price := bandPrice(width, int64(m), a, b, s.budget)
		if price <= s.budget {
			s.spend(price)
			allowance := price
			// Splits may revisit unusually heavy rows. Pay only the overrun.
			extra := s.budget / 2
			s.large(m)
			match = align(m, n, func(i, j int) int64 {
				s.tick()
				x, y := short[i], long[j]
				cost := x.cost + y.cost
				if cost > allowance {
					over := cost - allowance
					if over > extra || over > s.budget {
						return -1
					}
					s.spend(over)
					extra -= over
					allowance = 0
				} else {
					allowance -= cost
				}
				if flip {
					x, y = y, x
				}
				same, d := compareValues(s, Index(y.index), x.value, y.value)
				if same {
					return 1 << 30
				}
				return int64(similarity(s, d) * (1 << 30))
			})
		}
	}
	i := 0
	for j, y := range long {
		s.tick()
		if i < m && (match == nil || match[i] == j) {
			x := short[i]
			if flip {
				x, y = y, x
			}
			if same, d := compareValues(s, Index(y.index), x.value, y.value); !same {
				out = append(out, d)
			}
			i++
		} else if flip {
			out = append(out, NewDeleted(Index(y.index), y.value))
		} else {
			out = append(out, NewAdded(Index(y.index), y.value))
		}
	}
	return out
}
