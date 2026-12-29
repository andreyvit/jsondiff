package jsondiff

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

func checkLabels(t *testing.T, a, b []any, d Diff) {
	t.Helper()
	full := d.Format(a, ShowArrayIndex)
	hidden := d.Format(a, ShowArrayIndex, HideUnchangedProperties)
	i, j := 0, 0
	var changes []string
	for _, line := range strings.Split(full, "\n") {
		if line == " [" || line == " ]" {
			continue
		}
		label, v, _ := strings.Cut(line[3:], ": ")
		v = strings.TrimSuffix(v, ",")
		want := fmt.Sprint(i)
		if line[0] == '+' {
			want = fmt.Sprint(j)
		} else if line[0] == ' ' && i != j {
			want = fmt.Sprintf("%d -> %d", i, j)
		}
		if label != want || line[0] != '+' && (i >= len(a) || fmt.Sprintf("%q", a[i]) != v) || line[0] != '-' && (j >= len(b) || fmt.Sprintf("%q", b[j]) != v) {
			t.Fatalf("%v -> %v\n%s", a, b, full)
		}
		if line[0] != '+' {
			i++
		}
		if line[0] != '-' {
			j++
		}
		if line[0] != ' ' {
			changes = append(changes, strings.TrimSuffix(line, ","))
		}
	}
	if i != len(a) || j != len(b) || strings.ReplaceAll(hidden, ",\n", "\n") != strings.Join(append(append([]string{" ["}, changes...), " ]"), "\n") {
		t.Fatalf("%v -> %v\n%s\n%s", a, b, full, hidden)
	}
}
func TestLabels(t *testing.T) {
	for _, p := range [][2][]any{{{"a"}, {"a!", "c"}}, {{"a"}, {"b", "c"}}, {{"a", "b"}, {"b", "a"}}, {{"a", "b", "a"}, {"a", "a", "b"}}, {{"a", "a"}, {"b", "a", "a"}}} {
		checkLabels(t, p[0], p[1], CompareArrays(p[0], p[1]))
	}
	r := rand.New(rand.NewSource(42))
	gen := func() []any {
		v := make([]any, r.Intn(12))
		for i := range v {
			v[i] = string(rune('a' + r.Intn(4)))
		}
		return v
	}
	for n := 0; n < 1000; n++ {
		a, b := gen(), gen()
		checkLabels(t, a, b, CompareArrays(a, b))
	}
}
func TestDeepFormat(t *testing.T) {
	a := []any{"a"}
	for i := 1; i < 10000; i++ {
		a = []any{a}
	}
	out := Diff{}.Format(a, ShowArrayIndex)
	if strings.Count(out, "[") != 10000 || strings.Count(out, "]") != 10000 || strings.Count(out, "0: ") != 10000 || strings.Contains(out, strings.Repeat(" ", 130)) {
		t.Fatal("indent or content")
	}
}
