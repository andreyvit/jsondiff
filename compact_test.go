package jsondiff

import (
	"math/rand"
	"strconv"
	"strings"
	"testing"
)

func TestCompact(t *testing.T) {
	check := func(a, b, x, y string, pre, post int) {
		t.Helper()
		d := Diff{NewModified(Index(0), a, b)}
		out := d.Format([]any{a}, CompactModifiedStrings)
		var old, next []string
		for _, line := range strings.Split(out, "\n") {
			if line == " [" || line == " ]" {
				continue
			}
			if len(line) < 4 {
				t.Fatal(line)
			}
			if line[3] != '|' {
				if !strings.HasPrefix(line[3:], "... [") {
					t.Fatal(line)
				}
				continue
			}
			switch line[0] {
			case '-':
				old = append(old, line[4:])
			case '+':
				next = append(next, line[4:])
			default:
				t.Fatal(line)
			}
		}
		if len(old) == 0 || len(next) == 0 || strings.Join(old, "\n") != x || strings.Join(next, "\n") != y {
			t.Fatalf("%q -> %q: %q", a, b, out)
		}
		for _, n := range []int{pre, post} {
			if n > 0 && !strings.Contains(out, "... ["+strconv.Itoa(n)+" chars omitted] ...") {
				t.Fatal(out)
			}
		}
	}
	for _, pair := range [][2]string{{"", "\n"}, {"foo", "foo\n"}, {"foo\n", "foo\n\n"}, {"<x>&\"\n|\n... [300 chars omitted] ...", "\n\r\t "}} {
		check(pair[0], pair[1], pair[0], pair[1], 0, 0)
	}
	p, q := strings.Repeat("🍎", 300), strings.Repeat("界", 330)
	x, y := strings.Repeat("🍎", 40), strings.Repeat("界", 40)
	check(p+"a"+q, p+"b"+q, x+"a"+y, x+"b"+y, 260, 290)
	check("a"+strings.Repeat("x", 39)+"\n"+q, "b"+strings.Repeat("x", 39)+"\n"+q, "a"+strings.Repeat("x", 39)+"\n", "b"+strings.Repeat("x", 39)+"\n", 0, 330)
	r := rand.New(rand.NewSource(9))
	parts := []string{"\n", "|", "\r", "\"", " ", "... [999 chars omitted] ...", "🍎", "\xff", "<>&", "\x00", "+", "-", "\t"}
	for i := 0; i < 50000; i++ {
		gen := func() string {
			var b strings.Builder
			b.WriteByte('\n')
			for j := 0; j < 8; j++ {
				b.WriteString(parts[r.Intn(len(parts))])
			}
			return b.String()
		}
		a, b := gen(), gen()
		check(a, b, a, b, 0, 0)
	}
}
func TestCompactOptions(t *testing.T) {
	a, b := []any{"fixed", "a\nb"}, []any{"fixed", "c\nd"}
	d := CompareArrays(a, b)
	if out := d.Format(a); out != " [\n   \"fixed\",\n-  \"a\nb\"\n+  \"c\nd\"\n ]" {
		t.Fatal(out)
	}
	opts := []FormatOption{Colored, ShowArrayIndex, HideUnchangedProperties, CompactModifiedStrings}
	var w strings.Builder
	out := d.Format(a, opts...)
	if err := d.FormatTo(nil, &w, a, opts...); err != nil || w.String() != out || strings.Contains(out, "fixed") || !strings.Contains(out, "-  1:") || strings.Count(out, "\x1b[0m") != 6 {
		t.Fatal(out, err)
	}
	for _, v := range []string{"short", strings.Repeat("a", 256)} {
		before := []any{v + "b"}
		d := CompareArrays(before, []any{v + "c"})
		if d.Format(before) != d.Format(before, CompactModifiedStrings) {
			t.Fatal(v)
		}
	}
}
