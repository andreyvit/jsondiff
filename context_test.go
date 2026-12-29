package jsondiff

import (
	"context"
	"errors"
	"io"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	_ func(map[string]any, map[string]any) Diff                           = CompareObjects
	_ func([]any, []any) Diff                                             = CompareArrays
	_ func(Diff, any, ...FormatOption) string                             = Diff.Format
	_ func(context.Context, map[string]any, map[string]any) (Diff, error) = CompareObjectsContext
	_ func(context.Context, []any, []any) (Diff, error)                   = CompareArraysContext
	_ func(Diff, context.Context, any, ...FormatOption) (string, error)   = Diff.FormatContext
	_ func(Diff, context.Context, io.Writer, any, ...FormatOption) error  = Diff.FormatTo
)

type pollContext struct {
	context.Context
	remaining int
}

func (p *pollContext) Err() error {
	p.remaining--
	if p.remaining <= 0 {
		return context.Canceled
	}
	return nil
}
func TestContexts(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	expired, stop := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer stop()
	for _, c := range []context.Context{ctx, expired} {
		if d, e := CompareArraysContext(c, nil, nil); d != nil || e != c.Err() {
			t.Fatal(d, e)
		}
		if d, e := CompareObjectsContext(c, nil, nil); d != nil || e != c.Err() {
			t.Fatal(d, e)
		}
		if text, e := Diff(nil).FormatContext(c, nil); text != "" || !errors.Is(e, c.Err()) {
			t.Fatal(text, e)
		}
		if e := Diff(nil).FormatTo(c, nil, nil); e != c.Err() {
			t.Fatal(e)
		}
	}
	if d, e := CompareArraysContext(nil, nil, nil); d == nil || len(d) != 0 || e != nil {
		t.Fatal(d, e)
	}
	if d, e := CompareObjectsContext(nil, nil, nil); d == nil || len(d) != 0 || e != nil {
		t.Fatal(d, e)
	}
	for _, a := range []any{[]any(nil), map[string]any(nil)} {
		if text, e := Diff(nil).FormatContext(nil, a); e != nil || len(text) != 5 {
			t.Fatal(text, e)
		}
	}
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	Diff(nil).Format(nil)
}
func TestPolling(t *testing.T) {
	a, b := map[string]any{}, map[string]any{}
	for i := 0; i < 1200; i++ {
		a[strconv.Itoa(i)] = i
		b[strconv.Itoa(i)] = i + 1
	}
	l, r := []any{"a"}, []any{"b"}
	for i := 0; i < 2048; i++ {
		l = []any{l}
		r = []any{r}
	}
	a["deep"], b["deep"] = l, r
	a["wide"], b["wide"] = make([]any, 4096), make([]any, 4096)
	want := CompareObjects(a, b)
	out := want.Format(a)
	count := runtime.NumGoroutine()
	for k := 1; ; k++ {
		c := &pollContext{context.Background(), k}
		d, e := CompareObjectsContext(c, a, b)
		if e == context.Canceled && d == nil {
			continue
		}
		if e != nil || !reflect.DeepEqual(d, want) || k < 5 {
			t.Fatal(k, e)
		}
		break
	}
	for k := 1; ; k++ {
		c := &pollContext{context.Background(), k}
		text, e := want.FormatContext(c, a)
		if e == context.Canceled && text == "" {
			continue
		}
		if e != nil || text != out || k < 5 {
			t.Fatal(k, e)
		}
		break
	}
	if runtime.NumGoroutine() > count {
		t.Fatal("goroutine leak")
	}
	c, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	d, e := CompareObjectsContext(c, a, b)
	if e != nil {
		t.Fatal(e)
	}
	if text, e := d.FormatContext(c, a); text != out || e != nil {
		t.Fatal(e)
	}
}

type limitWriter struct {
	b       strings.Builder
	left    int
	failed  bool
	largest int
}

var errLimit = errors.New("limit")

func (w *limitWriter) Write(p []byte) (int, error) {
	if w.failed {
		panic("write after error")
	}
	w.largest = max(w.largest, len(p))
	n := min(len(p), w.left)
	w.b.Write(p[:n])
	w.left -= n
	if n < len(p) {
		w.failed = true
		return n, errLimit
	}
	return n, nil
}
func TestStreaming(t *testing.T) {
	a, b := []any{"a", "b", map[string]any{"x": "y\n"}}, []any{"b", "a", map[string]any{"x": "z\n"}}
	d := CompareArrays(a, b)
	for mask := 0; mask < 16; mask++ {
		var opts []FormatOption
		for i := 0; i < 4; i++ {
			if mask&(1<<i) != 0 {
				opts = append(opts, FormatOption(i))
			}
		}
		want := d.Format(a, opts...)
		for k := 0; k <= len(want); k++ {
			w := &limitWriter{left: k}
			e := d.FormatTo(nil, w, a, opts...)
			if w.b.String() != want[:k] || k < len(want) && e != errLimit || k == len(want) && e != nil {
				t.Fatal(k, e)
			}
		}
	}
	huge := []any{strings.Repeat("x", 1<<20)}
	w := &limitWriter{left: 2 << 20}
	if e := Diff(nil).FormatTo(nil, w, huge); e != nil || w.largest != 16<<10 || w.b.String() != Diff(nil).Format(huge) {
		t.Fatal(e, w.largest)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, x := range d {
				x.Similarity()
			}
			d.Format(a)
		}()
	}
	wg.Wait()
}

type alien struct{ Delta }

func FuzzFormat(f *testing.F) {
	for i := 0; i < 12; i++ {
		f.Add(i, int(^uint(0)>>1))
	}
	f.Fuzz(func(t *testing.T, kind, index int) {
		a := []any{1}
		ds := []Diff{{nil}, {(*Added)(nil)}, {alien{}}, {NewAdded(Name("x"), 1)}, {NewDeleted(Index(index), 1)}, {NewMoved(nil, Index(0), 1)}, {NewModified(Index(0), 1, 2), NewAdded(Index(0), 1)}, {NewArray(Index(0), nil)}, {NewObject(Index(0), nil)}, {NewDeleted(Index(0), 1), NewDeleted(Index(0), 1)}, {NewModified(Index(index), 1, 2)}, {NewMoved(Index(0), Index(index), 1)}}
		d := ds[uint(kind)%uint(len(ds))]
		text, e := d.FormatContext(nil, a)
		e2 := d.FormatTo(nil, io.Discard, a)
		if (e == nil) != (e2 == nil) || e != nil && text != "" || index != 0 && e == nil {
			t.Fatal(d, e)
		}
	})
}
