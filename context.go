package jsondiff

import "context"

// Unwind recursive walks immediately on cancellation or output failure.
// Only the private stop signal is caught. Caller panics propagate unchanged.
type stop struct{}
type progress struct {
	ctx   context.Context
	work  uint
	bytes int
	err   error
}

func (p *progress) finish(err *error) {
	if v := recover(); v != nil {
		if _, ok := v.(stop); !ok {
			panic(v)
		}
	}
	if p.err != nil {
		*err = p.err
	}
}
func (p *progress) fail(err error) { p.err = err; panic(stop{}) }
func (p *progress) start(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	p.ctx = ctx
	p.check()
}
func (p *progress) check() {
	if p.ctx != nil {
		if err := p.ctx.Err(); err != nil {
			p.fail(err)
		}
	}
}
func (p *progress) tick() {
	p.work++
	if p.work%1024 == 0 {
		p.check()
	}
}
func (p *progress) large(n int) {
	if n >= 1024 {
		p.check()
	}
}

// CompareObjectsContext compares two decoded JSON objects like [CompareObjects],
// polling ctx cooperatively with no background goroutines.
//
// A nil context is equivalent to context.Background(). If ctx is already done on
// entry or a poll finds ctx done, it returns nil and ctx.Err() directly (so
// errors.Is matches context.Canceled or context.DeadlineExceeded) with no partial
// [Diff]. Exhausting the internal matching work budget falls back to a coarser
// complete diff and returns err == nil.
func CompareObjectsContext(ctx context.Context, left, right map[string]any) (d Diff, err error) {
	s := newState()
	defer s.finish(&err)
	s.start(ctx)
	return compareObjects(s, left, right), nil
}

// CompareArraysContext compares two decoded JSON arrays like [CompareArrays],
// polling ctx cooperatively with no background goroutines.
//
// A nil context is equivalent to context.Background(). If ctx is already done on
// entry or a poll finds ctx done, it returns nil and ctx.Err() directly (so
// errors.Is matches context.Canceled or context.DeadlineExceeded) with no partial
// [Diff]. Exhausting the internal matching work budget falls back to a coarser
// complete diff and returns err == nil.
func CompareArraysContext(ctx context.Context, left, right []any) (d Diff, err error) {
	s := newState()
	defer s.finish(&err)
	s.start(ctx)
	return compareRootArrays(s, left, right), nil
}

const chunk = 16 << 10

func (p *progress) pollBytes(n int) {
	p.bytes += n
	if p.bytes >= chunk {
		p.bytes %= chunk
		p.check()
	}
}
