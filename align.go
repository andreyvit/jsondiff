package jsondiff

// Hirschberg splits the longer sequence.
// A negative score aborts the search and returns nil.
// Rows hold feasible counts of consumed short items, updated backwards in place.
func align(m, n int, score func(int, int) int64) []int {
	result := make([]int, m)
	f, b := make([]int64, m+1), make([]int64, m+1)
	aborted := false
	var solve func(int, int, int, int)
	solve = func(i, j, h, w int) {
		if h == 0 {
			return
		}
		if h == w {
			for x := 0; x < h; x++ {
				result[i+x] = j + x
			}
			return
		}
		if h == 1 {
			best := int64(-1)
			for y := 0; y < w; y++ {
				v := score(i, j+y)
				if v < 0 {
					aborted = true
					return
				}
				if v > best {
					best = v
					result[i] = j + y
				}
			}
			return
		}
		row := func(dp []int64, count int, reverse bool) {
			dp[0] = 0
			for y := 0; y < count; y++ {
				for x := min(y, h-1); x >= max(0, y-(w-h)); x-- {
					u, v := i+x, j+y
					if reverse {
						u, v = i+h-1-x, j+w-1-y
					}
					value := score(u, v)
					if value < 0 {
						aborted = true
						return
					}
					take := dp[x] + value
					if x == y || take > dp[x+1] {
						dp[x+1] = take
					}
				}
			}
		}
		mid := w / 2
		row(f, mid, false)
		if aborted {
			return
		}
		row(b, w-mid, true)
		if aborted {
			return
		}
		split := max(0, h-(w-mid))
		for x := split + 1; x <= min(mid, h); x++ {
			if f[x]+b[h-x] > f[split]+b[h-split] {
				split = x
			}
		}
		solve(i, j, split, mid)
		if aborted {
			return
		}
		solve(i+split, j+mid, h-split, w-mid)
	}
	solve(0, 0, m, n)
	if aborted {
		return nil
	}
	return result
}

// Return limit+1 for unaffordable bands without overflowing either product.
func mulCap(x, y, limit int64) int64 {
	if x > 0 && y > limit/x {
		return limit + 1
	}
	return x * y
}
func bandPrice(width, m, a, b, limit int64) int64 {
	half := limit / 2
	x := mulCap(width, a, half)
	if x > half {
		return limit + 1
	}
	y := mulCap(min(m, width), b, half-x)
	if y > half-x {
		return limit + 1
	}
	return 2 * (x + y)
}
