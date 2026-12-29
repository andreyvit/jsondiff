package jsondiff

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestCompactFraming(t *testing.T) {
	text := "hello\n- looks deleted\n"
	obj := map[string]any{"html": text}
	out := CompareObjects(nil, obj).Format(map[string]any(nil), CompactModifiedStrings)
	if out != " {\n+  \"html\": \"\n+    |hello\n+    |- looks deleted\n+    |\n+  \"\n }" {
		t.Fatal(out)
	}
	key := "x\n+  |fake\rz"
	for _, tc := range []struct {
		left []any
		d    Diff
		want string
	}{
		{[]any{text}, nil, "     |- looks deleted"},
		{[]any{text}, Diff{NewDeleted(Index(0), text)}, "-    |- looks deleted"},
		{[]any{text, 1}, Diff{NewMoved(Index(0), Index(1), text)}, "+    |- looks deleted"},
		{[]any{text}, Diff{NewModified(Index(0), text, 1)}, "-    |- looks deleted"},
		{[]any{1}, Diff{NewModified(Index(0), 1, text)}, "+    |- looks deleted"},
		{nil, Diff{NewAdded(Index(0), map[string]any{key: []any{text}})}, "+        |- looks deleted"},
		{[]any{"a\rb\r\n"}, nil, "     |a\n     |b\n     |"},
	} {
		out := tc.d.Format(tc.left, CompactModifiedStrings)
		if !strings.Contains(out, tc.want) || strings.ContainsAny(out, "\r") || strings.Contains(out, "\n+  |fake") {
			t.Fatal(out)
		}
	}
	for _, pair := range [][2]string{{"a\r\nb", "a\nb"}, {"a\rb", "a\r\nb"}, {"a\nb", "a\rb"}} {
		left := []any{pair[0]}
		out := CompareArrays(left, []any{pair[1]}).Format(left, CompactModifiedStrings)
		if out != " [\n-  "+strconv.Quote(pair[0])+"\n+  "+strconv.Quote(pair[1])+"\n ]" {
			t.Fatal(out)
		}
	}
	left := []any{"a\nb", "end"}
	d := CompareArrays(left, []any{"c\nd", "end"})
	if out := d.Format(left, CompactModifiedStrings, ShowArrayIndex); out != " [\n-  0: \"\n-    |a\n-    |b\n-  \",\n+  0: \"\n+    |c\n+    |d\n+  \",\n   1: \"end\"\n ]" {
		t.Fatal(out)
	}
}

func TestFormatCompatibility(t *testing.T) {
	before, after := map[string]any{"old": 1}, map[string]any{"new": 1}
	for _, tc := range []struct {
		d    Diff
		left any
	}{
		{CompareObjects(before, after), after},
		{Diff{NewModified(Index(2), 1, 2)}, []any{1}},
		{Diff{NewDeleted(Name("old"), 1), NewDeleted(Name("old"), 1)}, before},
		{Diff{nil, (*Added)(nil), alien{}, NewMoved(nil, nil, 1)}, []any{1}},
	} {
		tc.d.Format(tc.left)
		if _, err := tc.d.FormatContext(nil, tc.left); err == nil || tc.d.FormatTo(nil, io.Discard, tc.left) == nil {
			t.Fatal(tc.d)
		}
	}
	for _, d := range []Diff{{NewDeleted(Index(0), "redacted")}, {NewMoved(Index(0), Index(1), "redacted")}} {
		if out := d.Format([]any{"secret", 1}); strings.Contains(out, "secret") || !strings.Contains(out, "redacted") {
			t.Fatal(out)
		}
	}
	left := []any{"a", "b", "c"}
	if out := CompareArrays(left, []any{"x", "a", "b", "c"}).Format(left); !strings.Contains(out, "\"b\",\n   \"c\"") {
		t.Fatal(out)
	}
	nested := []any{map[string]any{"a": 1}, []any{1}}
	d := Diff{NewAdded(Index(0), 0), NewObject(Index(1), Diff{NewModified(Name("a"), 1, 2)}), NewArray(Index(2), Diff{NewModified(Index(0), 1, 2)})}
	if out := d.Format(nested, ShowArrayIndex); !strings.Contains(out, "0 -> 1: {") || !strings.Contains(out, "1 -> 2: [") {
		t.Fatal(out)
	}
}

func TestCumulativePolling(t *testing.T) {
	a := make([]any, 300)
	text := strings.Repeat("x", chunk-1)
	for i := range a {
		a[i] = text
	}
	w := &limitWriter{left: 5 * chunk}
	if err := (Diff{}).FormatTo(&pollContext{context.Background(), 4}, w, a); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestArrayWorkLimits(t *testing.T) {
	s := &diffState{budget: 400}
	lcsIndexPairs(s, 100, 100, func(i, j int) (int64, bool) { return 1, false })
	if s.budget != 300 {
		t.Fatal(s.budget)
	}
	s.budget = 40
	l, r := make([]candidate, 30), make([]candidate, 15)
	for i := range l {
		l[i].id = 1
	}
	for i := range r {
		r[i].id = 2
	}
	maybeMoved(s, nil, l, r)
	if s.budget != 20 {
		t.Fatal(s.budget)
	}
	d := CompareArrays([]any{"a", "b"}, []any{"b", "a"})
	if len(d) != 1 {
		t.Fatal(d)
	}
	if _, ok := d[0].(*Moved); !ok {
		t.Fatal(d)
	}
	if bandPrice(3, 2, 10, 20, 140) != 140 || bandPrice(math.MaxInt64, 1, 2, 1, 100) <= 100 {
		t.Fatal("band pricing")
	}
	s.budget = 80
	d = pairGap(s, nil, []candidate{{value: 1, cost: 10}}, []candidate{{value: "x", cost: 10}, {index: 1, value: 1, cost: 10}})
	if len(d) != 1 || d[0].(*Added).Position != Index(0) || s.budget != 0 {
		t.Fatal(d, s.budget)
	}
	if (&Moved{}).Similarity() != 0 || stringSimilarity(newState(), "\xff", "\xfe") != 0 {
		t.Fatal("invalid similarity")
	}
	s.budget = 10
	stringSimilarity(s, "abcdefgh", "abcdefgi")
	if s.budget != 0 {
		t.Fatal(s.budget)
	}
}

func TestRecordAlignment(t *testing.T) {
	for _, tc := range []struct{ n, heavy, size int }{
		{10, 1, 5000}, {100, 50, 200},
		{100, 0, 0}, {600, 0, 0}, {3000, 0, 0},
	} {
		n := tc.n
		a, b := make([]any, n), make([]any, n+1)
		b[0] = map[string]any{"extra": true}
		for i := range a {
			x, y := map[string]any{}, map[string]any{}
			for j := 0; j < 21; j++ {
				key := "field" + strconv.Itoa(j)
				x[key], y[key] = i+j, i+j
			}
			x["title"] = "item " + strconv.Itoa(i) + " A"
			y["title"] = "item " + strconv.Itoa(i) + " B"
			if i < tc.heavy {
				body := strings.Repeat("x", tc.size)
				x["field0"], y["field0"] = body, body
			}
			if n == 3000 {
				y["title"] = x["title"]
			}
			a[i], b[i+1] = x, y
		}
		s := newState()
		d := compareArrays(s, a, b)
		want := n + 1
		if n == 3000 {
			want = 1
		}
		if len(d) != want || s.budget == 0 {
			t.Fatal(n, len(d), s.budget)
		}
		if add, ok := d[0].(*Added); !ok || add.Position != Index(0) {
			t.Fatal(n, d[0])
		}
		for i, v := range d[1:] {
			o, ok := v.(*Object)
			if !ok || o.Position != Index(i+1) || len(o.Deltas) != 1 {
				t.Fatal(n, i, v)
			}
		}
		sibling := compareArrays(s, []any{"a", "b"}, []any{"b", "a"})
		if len(sibling) != 1 {
			t.Fatal(sibling)
		}
	}
	text := strings.Repeat("x", 900<<10)
	a := []any{"a", text}
	if out := CompareArrays(a, []any{"b", text}).Format(a, HideUnchangedProperties, CompactModifiedStrings); len(out) > 50 {
		t.Fatal(len(out))
	}
}

func TestLargeKeyWork(t *testing.T) {
	large := map[string]any{strings.Repeat("k", 1<<20): 1}
	small := make([]any, 50000)
	for i := range small {
		small[i] = map[string]any{"k": i}
	}
	s := newState()
	d := compareRootArrays(s, []any{large}, small)
	if len(d) != len(small) || s.budget < 1_000_000 {
		t.Fatal(len(d), s.budget)
	}
}

func TestRepeatedBandEvaluation(t *testing.T) {
	huge := make(map[string]any, 100000)
	for i := 0; i < 100000; i++ {
		huge[strconv.Itoa(i)] = i
	}
	l, r := make([]candidate, 128), make([]candidate, 129)
	for i := range l {
		l[i] = candidate{index: i, value: i, cost: 9}
		r[i+1] = candidate{index: i + 1, value: i, cost: 9}
	}
	r[0] = candidate{value: "extra", cost: 14}
	l[0].value = huge
	l[0].cost = weight(newState(), huge, defaultBudget) + 8
	// Repeatedly scoring the heavy first row must abort and pair positionally.
	d := pairGap(newState(), nil, l, r)
	if len(d) != 129 || !reflect.DeepEqual(d[len(d)-1], NewAdded(Index(128), 127)) {
		t.Fatal(len(d))
	}
}

func TestCanonicalIDs(t *testing.T) {
	a := map[string]any{"first": []any{1, true}, "second": map[string]any{"x": "y", "z": 3}}
	b := map[string]any{"second": map[string]any{"z": 3, "x": "y"}, "first": []any{1, true}}
	for i := 0; i < 100; i++ {
		// nil, false and zero deliberately share the same hash and weight.
		left, right := canonical(newState(), []any{a, nil, false, 0}, []any{b, 0, false, nil})
		if left[0] != right[0] || left[1] != right[3] || left[2] != right[2] || left[3] != right[1] || left[1] == left[2] || left[2] == left[3] {
			t.Fatal(left, right)
		}
	}
}

func TestStationaryGap(t *testing.T) {
	a, b := []any{"left", "keep", "old"}, []any{"right", "keep", "new"}
	// Sweep every allowance through the first fully funded comparison.
	full := newState()
	compareArrays(full, a, b)
	for budget := int64(0); budget <= defaultBudget-full.budget; budget++ {
		d := compareArrays(&diffState{budget: budget}, a, b)
		checkLabels(t, a, b, d)
		for _, delta := range d {
			switch x := delta.(type) {
			case *Moved:
				if x.OldPosition == x.NewPosition {
					t.Fatal(budget, x)
				}
			case *Modified:
				if x.OldValue == x.NewValue {
					t.Fatal(budget, x)
				}
			}
		}
	}
}

func TestNumberAlignment(t *testing.T) {
	s := newState()
	if s.fingerprint(json.Number("1")) == s.fingerprint("1") || weight(s, json.Number("123"), 100) != 4 {
		t.Fatal("number fingerprint or weight")
	}
	a, b := make([]any, 200), make([]any, 201)
	b[0] = map[string]any{"extra": true}
	for i := range a {
		x, y := map[string]any{}, map[string]any{}
		for j := 0; j < 22; j++ {
			key := "field" + strconv.Itoa(j)
			v := json.Number(strconv.Itoa(i*22 + j))
			x[key], y[key] = v, v
		}
		a[i], b[i+1] = x, y
	}
	b[200].(map[string]any)["field0"] = json.Number("-1")
	d := CompareArrays(a, b)
	if len(d) != 2 || d[0].(*Added).Position != Index(0) || d[1].(*Object).Position != Index(200) {
		t.Fatal(len(d))
	}
}

func TestUnchangedItemsLeaveBudgetForTags(t *testing.T) {
	items := []any{map[string]any{"body": strings.Repeat("x", 2100000)}, 1}
	a := map[string]any{"items": items, "tags": []any{"a", "b"}}
	b := map[string]any{"items": items, "tags": []any{"new", "a", "b"}}
	want := Diff{NewArray(Name("tags"), Diff{NewAdded(Index(0), "new")})}
	if d := CompareObjects(a, b); !reflect.DeepEqual(d, want) {
		t.Fatal(d)
	}
}

func TestFilteredAdditions(t *testing.T) {
	left := []any(nil)
	d := CompareArrays(left, []any{"a", "b"})[1:]
	if out := d.Format(left); out != " [\n+  \"b\"\n ]" {
		t.Fatal(out)
	}
	if _, err := d.FormatContext(nil, left); err == nil || d.FormatTo(nil, io.Discard, left) == nil {
		t.Fatal("accepted missing index")
	}
	d = Diff{NewAdded(Index(5), "c"), d[0]}
	if out := d.Format(left, ShowArrayIndex); out != " [\n+  1: \"b\",\n+  5: \"c\"\n ]" {
		t.Fatal(out)
	}
}

type cancelWriter struct {
	cancel context.CancelFunc
	n      int
}

func (w *cancelWriter) Write(p []byte) (int, error) {
	w.cancel()
	w.n += len(p)
	return len(p), nil
}
func TestPollBeforeWrite(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := &cancelWriter{cancel: cancel}
	a := []any{strings.Repeat("a", 16367), strings.Repeat("b", 16384)}
	if err := (Diff{}).FormatTo(ctx, w, a); err != context.Canceled || w.n > chunk {
		t.Fatal(err, w.n)
	}
}
