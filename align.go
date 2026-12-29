package jsondiff

// Hirschberg splits the longer sequence. Each row stores scores for the
// feasible counts of consumed short items, updated backwards in place.
func align(m, n int, score func(int, int) int64) []int {
	result := make([]int, m)
	f, b := make([]int64, m+1), make([]int64, m+1)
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
				if v := score(i, j+y); v > best {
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
					take := dp[x] + score(u, v)
					if x == y || take > dp[x+1] {
						dp[x+1] = take
					}
				}
			}
		}
		mid := w / 2
		row(f, mid, false)
		row(b, w-mid, true)
		split := max(0, h-(w-mid))
		for x := split + 1; x <= min(mid, h); x++ {
			if f[x]+b[h-x] > f[split]+b[h-split] {
				split = x
			}
		}
		solve(i, j, split, mid)
		solve(i+split, j+mid, h-split, w-mid)
	}
	solve(0, 0, m, n)
	return result
}
