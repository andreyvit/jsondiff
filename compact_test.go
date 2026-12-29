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
		normalize := func(v string) string { return strings.ReplaceAll(strings.ReplaceAll(v, "\r\n", "\n"), "\r", "\n") }
		if strings.Contains(out, "\r") {
			t.Fatal(out)
		}
		if a != b && normalize(a) == normalize(b) {
			if out != " [\n-  "+strconv.Quote(a)+"\n+  "+strconv.Quote(b)+"\n ]" {
				t.Fatal(out)
			}
			return
		}
		x, y = normalize(x), normalize(y)
		var old, next []string
		for _, line := range strings.Split(out, "\n") {
			if line == " [" || line == " ]" {
				continue
			}
			if line == `-  "` || line == `+  "` {
				continue
			}
			if len(line) < 6 || line[1:5] != "    " {
				t.Fatal(line)
			}
			if line[5] != '|' {
				if !strings.HasPrefix(line[5:], "... [") {
					t.Fatal(line)
				}
				continue
			}
			switch line[0] {
			case '-':
				old = append(old, line[6:])
			case '+':
				next = append(next, line[6:])
			default:
				t.Fatal(line)
			}
		}
		if len(old) == 0 || len(next) == 0 || strings.Join(old, "\n") != x || strings.Join(next, "\n") != y {
			t.Fatalf("%q -> %q: %q", a, b, out)
		}
		for _, n := range []int{pre, post} {
			if n > 0 && !strings.Contains(out, "... ["+strconv.Itoa(n)+" unchanged chars omitted] ...") {
				t.Fatal(out)
			}
		}
	}
	for _, pair := range [][2]string{{"", "\n"}, {"foo", "foo\n"}, {"foo\n", "foo\n\n"}, {"<x>&\"\n|\n... [300 unchanged chars omitted] ...", "\n\r\t "}} {
		check(pair[0], pair[1], pair[0], pair[1], 0, 0)
	}
	p, q := strings.Repeat("🍎", 300), strings.Repeat("界", 330)
	x, y := strings.Repeat("🍎", 40), strings.Repeat("界", 40)
	check(p+"a"+q, p+"b"+q, x+"a"+y, x+"b"+y, 260, 290)
	check("a"+strings.Repeat("x", 39)+"\n"+q, "b"+strings.Repeat("x", 39)+"\n"+q, "a"+strings.Repeat("x", 39)+"\n", "b"+strings.Repeat("x", 39)+"\n", 0, 330)
	r := rand.New(rand.NewSource(9))
	parts := []string{"\n", "|", "\r", "\"", " ", "... [999 unchanged chars omitted] ...", "🍎", "\xff", "<>&", "\x00", "+", "-", "\t"}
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
	if err := d.FormatTo(nil, &w, a, opts...); err != nil || w.String() != out || strings.Contains(out, "fixed") || !strings.Contains(out, "-  1:") || strings.Count(out, "\x1b[0m") != 8 {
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

func TestCompactKeyEscapes(t *testing.T) {
	for _, key := range []string{"x\ny", "x\\ny"} {
		out := (Diff{}).Format(map[string]any{key: 1}, CompactModifiedStrings)
		if !strings.Contains(out, strconv.Quote(key)+": 1") {
			t.Fatal(out)
		}
	}
}
