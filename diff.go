package jsondiff

import (
	"reflect"
)

// Diff retains input values. Treat inputs and deltas as immutable, including
// during formatting and on-demand similarity scoring.
type Diff []Delta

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

// Price entire subtrees before testing equality. A failed match can visit
// keys in any order without changing how much budget remains.
func weight(s *diffState, v any, limit int64) int64 {
	s.tick()
	n := int64(1)
	switch x := v.(type) {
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
	index, gap int
	value      any
	cost       int64
}

func CompareArrays(left, right []any) Diff {
	if len(left) == 0 && len(right) == 0 {
		return Diff{}
	}
	return compareRootArrays(newState(), left, right)
}
func compareRootArrays(s *diffState, a, b []any) Diff {
	// Check a singleton only at the root. Repeating the subtree scan at
	// every nested singleton would make a deep chain quadratic.
	if len(a) == 1 && len(b) == 1 && jsonEqual(s, a[0], b[0]) {
		return Diff{}
	}
	return compareArrays(s, a, b)
}
func compareArrays(s *diffState, a, b []any) Diff {
	out := Diff{}
	if len(a) == 1 && len(b) == 1 {
		if same, d := compareValues(s, Index(0), a[0], b[0]); !same {
			out = append(out, d)
		}
		return out
	}
	start := 0
	for start < min(len(a), len(b)) && s.budget > 0 && jsonEqual(s, a[start], b[start]) {
		start++
	}
	if start == len(a) && start == len(b) {
		return out
	}
	if s.budget == 0 {
		return positional(s, out, a, b, 0)
	}
	weights := func(v []any) []int64 {
		s.large(len(v) - start)
		w := make([]int64, len(v)-start)
		for i := range w {
			s.tick()
			w[i] = weight(s, v[start+i], s.budget)
			if !s.spend(w[i]) {
				break
			}
		}
		return w
	}
	wa, wb := weights(a), weights(b)
	if s.budget == 0 {
		return positional(s, out, a, b, start)
	}
	floor := s.budget - s.budget/4
	pairs := lcsIndexPairs(s, len(wa), len(wb), func(i, j int) (int64, bool) {
		cost := min(wa[i], wb[j])
		return cost, cost <= s.budget-floor && jsonEqual(s, a[start+i], b[start+j])
	})
	collect := func(v []any, w []int64, left bool) []candidate {
		var c []candidate
		gap := 0
		for i, cost := range w {
			s.tick()
			if gap < len(pairs) && ((left && pairs[gap].Left == i) || (!left && pairs[gap].Right == i)) {
				gap++
				continue
			}
			c = append(c, candidate{i + start, gap, v[i+start], cost + 8})
		}
		return c
	}
	l, r := collect(a, wa, true), collect(b, wb, false)
	s.large(len(r))
	used := make([]bool, len(r))
	free := l[:0]
	for _, x := range l {
		s.tick()
		moved := false
		for j, y := range r {
			s.tick()
			if !s.spend(1) {
				break
			}
			if used[j] {
				continue
			}
			if !s.spend(min(x.cost, y.cost) - 8) {
				break
			}
			if jsonEqual(s, x.value, y.value) {
				used[j] = true
				moved = true
				out = append(out, NewMoved(Index(x.index), Index(y.index), x.value))
				break
			}
		}
		if !moved {
			free = append(free, x)
		}
	}
	l = free
	free = r[:0]
	for j, x := range r {
		s.tick()
		if !used[j] {
			free = append(free, x)
		}
	}
	r = free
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
		if s.spend(2 * (width*a + min(int64(m), width)*b)) {
			s.large(m)
			match = align(m, n, func(i, j int) int64 {
				s.tick()
				if s.budget == 0 {
					return 0
				}
				x, y := short[i], long[j]
				if flip {
					x, y = y, x
				}
				same, d := compareValues(s, Index(y.index), x.value, y.value)
				if same {
					return 1 << 30
				}
				return int64(similarity(s, d) * (1 << 30))
			})
			if s.budget == 0 {
				match = nil
			}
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
