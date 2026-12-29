package jsondiff

import (
	"reflect"
	"unicode/utf8"
)

func unit(v float64) float64 {
	if !(v > 0) {
		return 0
	}
	return min(1, v)
}
func ratio(a, b float64) float64 {
	if a == b {
		return 1
	}
	r := a / b
	if r > 1 {
		r = 1 / r
	}
	return unit(r)
}
func similarity(s *diffState, d Delta) float64 {
	s.tick()
	var children []Delta
	switch x := d.(type) {
	case *Modified:
		if reflect.TypeOf(x.OldValue) != reflect.TypeOf(x.NewValue) {
			return .3
		}
		var r float64
		switch v := x.OldValue.(type) {
		case string:
			r = stringSimilarity(s, v, x.NewValue.(string))
		case float64:
			r = ratio(v, x.NewValue.(float64))
		}
		return .6 + float64(.4*r)
	case *Moved:
		return .6 + float64(.4*ratio(float64(x.OldPosition.(Index)), float64(x.NewPosition.(Index))))
	case *Array:
		children = x.Deltas
	case *Object:
		children = x.Deltas
	default:
		return unit(d.Similarity())
	}
	if len(children) == 0 {
		return 1
	}
	var sum float64
	for _, child := range children {
		sum += similarity(s, child)
	}
	return unit(sum / float64(len(children)))
}

func stringSimilarity(s *diffState, a, b string) float64 {
	if s.ctx == nil && a == b {
		return 1
	}
	if len(a) == 0 && len(b) == 0 {
		return 1
	}
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	common := 0
	for len(a) > 0 && len(b) > 0 {
		x, n := utf8.DecodeRuneInString(a)
		y, m := utf8.DecodeRuneInString(b)
		if x != y {
			break
		}
		s.tick()
		common++
		a, b = a[n:], b[m:]
	}
	for len(a) > 0 && len(b) > 0 {
		x, n := utf8.DecodeLastRuneInString(a)
		y, m := utf8.DecodeLastRuneInString(b)
		if x != y {
			break
		}
		s.tick()
		common++
		a, b = a[:len(a)-n], b[:len(b)-m]
	}
	count := func(v string) int {
		if s.ctx == nil {
			return utf8.RuneCountInString(v)
		}
		n := 0
		for range v {
			s.tick()
			n++
		}
		return n
	}
	n, m := count(a), count(b)
	matches := common
	if n > 0 && m > 0 && s.budget > 0 {
		if len(a) == n && len(b) == m && utf8.ValidString(a) && utf8.ValidString(b) {
			matches += length(s, n, m, func(i, j int) bool { return a[i] == b[j] })
		} else {
			s.large(n + m)
			x, y := []rune(a), []rune(b)
			matches += length(s, n, m, func(i, j int) bool { return x[i] == y[j] })
		}
	}
	return unit(float64(matches) / float64(n+common) * (float64(matches) / float64(m+common)))
}

// Each reachable edit path supplies a lower bound even if we run out of work.
func length(s *diffState, n, m int, eq func(int, int) bool) int {
	var v []int
	best := 0
	for d := 0; d <= n+m; d++ {
		if d >= len(v)/2 {
			next := make([]int, 2*len(v)+5)
			copy(next[len(next)/2-len(v)/2:], v)
			v = next
		}
		for k := -d; k <= d; k += 2 {
			if !s.spend(1) {
				return best
			}
			x := advance(v, k, d)
			y := x - k
			if x > n || y > m {
				v[len(v)/2+k] = x
				continue
			}
			for x < n && y < m && eq(x, y) {
				if !s.spend(1) {
					return best
				}
				x++
				y++
				best = max(best, (x+y-d)/2)
			}
			v[len(v)/2+k] = x
			if x == n && y == m {
				return best
			}
		}
	}
	return best
}
