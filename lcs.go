package jsondiff

import "math"

type lcsIndexPair struct{ Left, Right int }

// A frontier at distance d has d+1 reachable diagonals. The previous
// distance occupies the intervening slots, so updates can be in place.
func advance(v []int, k, d int) int {
	if d == 0 {
		return 0
	}
	if k == -d || k != d && v[len(v)/2+k-1] < v[len(v)/2+k+1] {
		return v[len(v)/2+k+1]
	}
	return v[len(v)/2+k-1] + 1
}

// Bisect at the first overlap of forward and backward shortest paths.
// Coordinates on the backward frontier count from the far end.
func bisect(n, m int, f, b []int, eq func(int, int) bool, step func() bool) (int, int) {
	off := len(f) / 2
	for d := 0; d < off; d++ {
		for side, v := range [][]int{f, b} {
			for k := -d; k <= d; k += 2 {
				if !step() {
					return 0, 0
				}
				x := advance(v, k, d)
				y := x - k
				if x > n || y > m {
					v[off+k] = x
					continue
				}
				for x < n && y < m {
					i, j := x, y
					if side == 1 {
						i, j = n-1-x, m-1-y
					}
					if !eq(i, j) {
						break
					}
					x++
					y++
				}
				v[off+k] = x
				other := n - m - k
				radius := d - 1 + side
				if other >= -radius && other <= radius && (other+radius)%2 == 0 {
					rev := b
					if side == 1 {
						rev = f
					}
					if x+rev[off+other] >= n {
						if side == 1 {
							return n - x, m - y
						}
						return x, y
					}
				}
			}
		}
	}
	return 0, 0
}

func lcsIndexPairs(s *diffState, n, m int, check func(int, int) (int64, bool)) []lcsIndexPair {
	if n == 0 || m == 0 {
		return nil
	}
	floor := s.budget - s.budget/4
	step := func() bool {
		s.tick()
		if s.budget <= floor {
			return false
		}
		s.budget--
		return true
	}
	eq := func(i, j int) bool {
		s.tick()
		if s.budget <= floor {
			return false
		}
		cost, ok := check(i, j)
		if cost > s.budget-floor {
			s.budget = floor
			return false
		}
		s.budget -= cost
		return ok
	}
	radius := min(n+m, int(math.Sqrt(float64(s.budget-floor)))+2)
	s.large(radius)
	f, b := make([]int, 2*radius+1), make([]int, 2*radius+1)
	var pairs []lcsIndexPair
	type box struct{ i, j, endI, endJ int }
	stack := []box{{0, 0, n, m}}
	for len(stack) > 0 {
		z := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		i, j, u, v := z.i, z.j, z.endI, z.endJ
		// Negative endJ marks an already verified common suffix.
		if v < 0 {
			for i < u {
				s.tick()
				pairs = append(pairs, lcsIndexPair{i, j})
				i++
				j++
			}
			continue
		}
		for i < u && j < v && eq(i, j) {
			pairs = append(pairs, lcsIndexPair{i, j})
			i++
			j++
		}
		for i < u && j < v && eq(u-1, v-1) {
			u--
			v--
		}
		if u < z.endI {
			stack = append(stack, box{u, v, z.endI, -1})
		}
		if u == i || v == j || s.budget <= floor {
			continue
		}
		x, y := bisect(u-i, v-j, f, b, func(x, y int) bool { return eq(i+x, j+y) }, step)
		if x == 0 && y == 0 || i+x == u && j+y == v {
			continue
		}
		stack = append(stack, box{i + x, j + y, u, v}, box{i, j, i + x, j + y})
	}
	return pairs
}
