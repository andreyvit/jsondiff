package jsondiff

import (
	"fmt"
	"math"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestReference(t *testing.T) {
	for p := 1; p < 128; p++ {
		for q := 1; q < 128; q++ {
			a, b := strconv.FormatInt(int64(p), 2)[1:], strconv.FormatInt(int64(q), 2)[1:]
			var dp [8][8]int
			for i := range a {
				for j := range b {
					dp[i+1][j+1] = max(dp[i][j+1], dp[i+1][j])
					if a[i] == b[j] {
						dp[i+1][j+1] = dp[i][j] + 1
					}
				}
			}
			pairs := lcsIndexPairs(newState(), len(a), len(b), func(i, j int) (int64, bool) { return 1, a[i] == b[j] })
			x, y := -1, -1
			for _, v := range pairs {
				if v.Left <= x || v.Right <= y || a[v.Left] != b[v.Right] {
					t.Fatal(a, b, pairs)
				}
				x, y = v.Left, v.Right
			}
			if len(pairs) != dp[len(a)][len(b)] || length(newState(), len(a), len(b), func(i, j int) bool { return a[i] == b[j] }) != dp[len(a)][len(b)] {
				t.Fatal(a, b, pairs, dp[len(a)][len(b)])
			}
		}
	}
}
func TestBand(t *testing.T) {
	for seed := 0; seed < 20; seed++ {
		for n := 1; n < 32; n++ {
			for m := 1; m <= n; m++ {
				score := func(i, j int) int64 { return int64((i*13 + j*7 + i*j) % (seed + 1)) }
				var dp [33][33]int64
				for i := 1; i <= m; i++ {
					for j := i; j <= n; j++ {
						dp[i][j] = dp[i-1][j-1] + score(i-1, j-1)
						if j > i {
							dp[i][j] = max(dp[i][j], dp[i][j-1])
						}
					}
				}
				var sum int64
				prev := -1
				for i, j := range align(m, n, score) {
					if j <= prev || j >= n {
						t.Fatal(i, j)
					}
					sum += score(i, j)
					prev = j
				}
				if sum != dp[m][n] {
					t.Fatal(seed, m, n, sum, dp[m][n])
				}
			}
		}
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	align(1024, 2048, func(i, j int) int64 { return 0 })
	runtime.ReadMemStats(&after)
	if after.TotalAlloc-before.TotalAlloc > 1<<20 {
		t.Fatal("nonlinear allocation")
	}
}
func TestBudget(t *testing.T) {
	a, b := []any{"a", "b", "c", "a", "d"}, []any{"z", "a", "a", "d", "b", "e"}
	for budget := int64(0); budget <= defaultBudget; budget = max(budget+1, budget*2-2048) {
		d := compareArrays(&diffState{budget: budget}, a, b)
		checkLabels(t, a, b, d)
		for _, v := range d {
			if x, ok := v.(*Moved); ok && x.OldPosition == x.NewPosition {
				t.Fatal(d)
			}
			if x, ok := v.(*Modified); ok && x.OldValue == x.NewValue {
				t.Fatal(d)
			}
		}
	}
	checkLabels(t, a, b, CompareArrays(a, b))
	x := map[string]any{"a": a, "b": b, "c": 42}
	y := map[string]any{"a": b, "b": a, "c": 42}
	run := func() Diff { return compareArrays(&diffState{budget: 320}, []any{x, y}, []any{y, x, x}) }
	want := run()
	for i := 0; i < 100; i++ {
		if !reflect.DeepEqual(want, run()) {
			t.Fatal("unstable")
		}
	}
}
func TestSimilarityBounds(t *testing.T) {
	if len(CompareArrays([]any{[]any(nil), map[string]any(nil)}, []any{[]any{}, map[string]any{}})) != 0 {
		t.Fatal("typed nil")
	}
	for _, d := range []Delta{NewArray(nil, nil), NewObject(nil, nil), NewMoved(Index(0), Index(0), nil), NewModified(nil, "", "")} {
		if d.Similarity() != 1 {
			t.Fatal(d)
		}
	}
	for _, a := range []any{math.NaN(), math.Inf(-1), -1., 0., 1., "", "é", "é🍎", "\xff"} {
		for _, b := range []any{0., 1., "", "🍎", "\xfe"} {
			if v := NewModified(nil, a, b).Similarity(); !(v >= 0 && v <= 1) {
				t.Fatal(v)
			}
		}
	}
	if stringSimilarity(newState(), "é🍎", "é") != .5 || stringSimilarity(newState(), "", "a") != 0 {
		t.Fatal("rune ratio")
	}
}
func TestAlignment(t *testing.T) {
	var a, b []any
	for i := 0; i < 200; i++ {
		if i == 87 {
			b = append(b, map[string]any{"name": "new"})
		}
		a = append(a, map[string]any{"name": fmt.Sprintf("item %d A", i)})
		b = append(b, map[string]any{"name": fmt.Sprintf("item %d B", i)})
	}
	d := CompareArrays(a, b)
	if len(d) != 201 {
		t.Fatal(len(d))
	}
	if x, ok := d[87].(*Added); !ok || x.Position != Index(87) {
		t.Fatal(d[87])
	}
}
func htmlPair() (map[string]any, map[string]any) {
	return map[string]any{"html": strings.Repeat("<p>a</p>", 6698) + "a"}, map[string]any{"html": strings.Repeat("<p>b</p>", 6727) + "bbb"}
}
func BenchmarkHTML(b *testing.B) {
	x, y := htmlPair()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		CompareObjects(x, y)
	}
}
func BenchmarkWideGap(b *testing.B) {
	a := []any{strings.Repeat("a", 300)}
	v := make([]any, 4096)
	for i := range v {
		v[i] = "b"
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		CompareArrays(a, v)
	}
}
func TestStress(t *testing.T) {
	x, y := htmlPair()
	d := CompareObjects(x, y)
	if len(d) != 1 || d[0].Similarity() <= 0 {
		t.Fatal(d)
	}
	if len(CompareArrays([]any{x["html"]}, []any{y["html"]})) != 1 {
		t.Fatal()
	}
	for _, n := range []int{64, 60, 3000, 4096} {
		a, b := make([]any, n), make([]any, n)
		for i := range a {
			switch n {
			case 60:
				a[i] = map[string]any{"name": "a", "id": i}
				b[i] = map[string]any{"name": "b", "id": i}
			case 64:
				a[i] = strings.Repeat("x", 256)
				b[i] = strings.Repeat("y", 256)
			default:
				a[i] = "abcdefghA"
				b[i] = "abcdefghB"
			}
		}
		if n == 4096 {
			for _, size := range []int{300, 53585} {
				if len(CompareArrays([]any{strings.Repeat("a", size)}, b)) != n {
					t.Fatal(size)
				}
			}
		} else if len(CompareArrays(a, b)) != n {
			t.Fatal(n)
		}
	}
	for _, width := range []int{1, 2, 3} {
		a, b := []any{"a"}, []any{"b"}
		depth := 10000
		if width == 3 {
			depth = 8
		}
		for i := 0; i < depth; i++ {
			switch width {
			case 1:
				a, b = []any{a}, []any{b}
			case 2:
				a, b = []any{a, 0}, []any{b, 0}
			case 3:
				a, b = []any{a, a}, []any{b, b, b}
			}
		}
		if len(CompareArrays(a, b)) == 0 {
			t.Fatal(width)
		}
	}
}
