package jsondiff

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// FormatOption configures [Diff.Format], [Diff.FormatContext], and
// [Diff.FormatTo]. Treat these constants as opaque; do not rely on their
// underlying type or integer values.
type FormatOption int

const (
	// ShowArrayIndex prefixes array elements with their 0-based index. Unchanged
	// or nested elements whose index shifted between left and right are labeled
	// "old -> new".
	ShowArrayIndex FormatOption = iota
	// Colored wraps added and deleted lines in ANSI SGR escape sequences taken
	// from [AsciiStyles].
	Colored
	// HideUnchangedProperties omits unchanged object properties and unchanged
	// array elements from the formatted output.
	HideUnchangedProperties
	// CompactModifiedStrings displays multiline strings (including added, deleted,
	// and unchanged values) and modified strings with a shared prefix or suffix
	// over 256 runes as literal | gutter lines, preserving <, >, and & without
	// escaping. Join the contents after | with newlines; a final empty | line
	// represents a trailing newline. CR and CRLF normalize to LF, except changes
	// that differ only in line endings, which use Go-quoted strings. Shared prefix
	// or suffix runs longer than 256 runes are abbreviated with
	// "... [N unchanged chars omitted] ...", keeping 40 runes of context next to
	// the change. Object keys containing CR, LF, or backslash are Go-escaped.
	CompactModifiedStrings
)

// Format renders diff against left (the original "before" value passed to
// [CompareObjects] or [CompareArrays]) as human-readable text.
//
// Output is meant for display, not for parsing as JSON. Format ignores
// incompatible deltas (while still rendering filtered out-of-range array
// additions) and panics if left is neither map[string]any nor []any. Use
// [Diff.FormatContext] or [Diff.FormatTo] to validate delta types, positions,
// and input types (without checking stored values such as Modified.OldValue
// against left) or to support cancellation.
func (diff Diff) Format(left any, opts ...FormatOption) string {
	var out strings.Builder
	err := diff.format(nil, &out, left, true, opts...)
	if err != nil {
		panic(err)
	}
	return out.String()
}

// FormatContext validates input types, delta types, and positions (without
// checking stored values against left) and formats diff atomically, returning an
// empty string and an error on invalid input, mismatched deltas, or observed
// context cancellation. A nil context is equivalent to context.Background().
// Context errors are returned directly as ctx.Err().
func (diff Diff) FormatContext(ctx context.Context, left any, opts ...FormatOption) (string, error) {
	var b strings.Builder
	if err := diff.FormatTo(ctx, &b, left, opts...); err != nil {
		return "", err
	}
	return b.String(), nil
}

// FormatTo validates input types, delta types, and positions (without checking
// stored values against left) and streams formatted output to w in bounded
// chunks, polling ctx cooperatively. A nil context is equivalent to
// context.Background().
//
// Pre-write errors (a nil writer, a pre-cancelled context, or an unsupported
// left type) return without writing to w. Mid-stream errors (invalid or
// mismatched deltas, writer failures, or observed cancellation) can leave a
// partial prefix in w. For files and sockets, wrap w in a bufio.Writer and flush
// it afterward. To cap output size, wrap w in a writer that enforces a byte
// limit.
func (diff Diff) FormatTo(ctx context.Context, w io.Writer, left any, opts ...FormatOption) (err error) {
	return diff.format(ctx, w, left, false, opts...)
}
func (diff Diff) format(ctx context.Context, w io.Writer, left any, lenient bool, opts ...FormatOption) (err error) {
	f := asciiFormatter{w: w, lenient: lenient}
	defer f.finish(&err)
	f.start(ctx)
	if w == nil {
		return errors.New("nil writer")
	}
	for _, opt := range opts {
		f.tick()
		switch opt {
		case ShowArrayIndex:
			f.config.ShowArrayIndex = true
		case CompactModifiedStrings:
			f.config.compact = true
		case Colored:
			f.config.Coloring = true
		case HideUnchangedProperties:
			f.config.HideUnchangedProperties = true
		}
	}
	if v, ok := left.(map[string]any); ok {
		f.formatObject(v, diff)
	} else if v, ok := left.([]any); ok {
		f.formatArray(v, diff)
	} else {
		return fmt.Errorf("expected map[string]any or []any, got %T", left)
	}
	return nil
}

type asciiFormatter struct {
	progress
	w               io.Writer
	started, styled bool
	lenient         bool
	config          asciiFormatterConfig

	path    []string
	size    []int
	inArray []bool
}

type asciiFormatterConfig struct {
	compact                 bool
	ShowArrayIndex          bool
	Coloring                bool
	HideUnchangedProperties bool
}

func (f *asciiFormatter) formatObject(left map[string]any, df Diff) {
	f.addLineWith(AsciiSame, "{")
	f.push("ROOT", len(left), false)
	f.processObject(left, df)
	f.pop()
	f.addLineWith(AsciiSame, "}")
}

func (f *asciiFormatter) formatArray(left []any, df Diff) {
	f.addLineWith(AsciiSame, "[")
	f.push("ROOT", len(left), true)
	f.processArray(left, df)
	f.pop()
	f.addLineWith(AsciiSame, "]")
}

func (f *asciiFormatter) require(ok bool) bool {
	if !ok && !f.lenient {
		f.fail(errors.New("invalid diff or mismatched input"))
	}
	return ok
}
func (f *asciiFormatter) positionOf(delta Delta) Position {
	f.tick()
	if !f.require(delta != nil && !(reflect.ValueOf(delta).Kind() == reflect.Pointer && reflect.ValueOf(delta).IsNil())) {
		return nil
	}
	switch d := delta.(type) {
	case *Added:
		return d.Position
	case *Deleted:
		return d.Position
	case *Modified:
		return d.Position
	case *Object:
		return d.Position
	case *Array:
		return d.Position
	case *Moved:
		return d.NewPosition
	}
	f.require(false)
	return nil
}

func (f *asciiFormatter) processArray(array []any, deltas []Delta) {
	old, next := map[int]Delta{}, map[int]Delta{}
	n := len(array)
	for _, delta := range deltas {
		pos, ok := f.positionOf(delta).(Index)
		if !f.require(ok && pos >= 0) {
			continue
		}
		idx := int(pos)
		if _, deleted := delta.(*Deleted); !deleted && !f.require(next[idx] == nil) {
			continue
		}
		switch d := delta.(type) {
		case *Deleted:
			if !f.require(idx < len(array) && old[idx] == nil) {
				continue
			}
			old[idx] = d
			n--
			continue
		case *Added:
			n++
		case *Moved:
			src, ok := d.OldPosition.(Index)
			if !f.require(ok && src >= 0 && int(src) < len(array) && old[int(src)] == nil) {
				continue
			}
			old[int(src)] = d
		}

		next[idx] = delta
	}
	// Set aside filtered additions from the highest index down. Each one
	// reduces the target length and can invalidate another position.
	var positions, trailing []int
	for idx := range next {
		f.tick()
		if !f.require(idx < n) {
			positions = make([]int, 0, len(next))
			for k := range next {
				positions = append(positions, k)
			}
			sort.Ints(positions)
			break
		}
	}
	for i := len(positions) - 1; i >= 0 && positions[i] >= n; i-- {
		idx := positions[i]
		switch d := next[idx].(type) {
		case *Added:
			trailing = append(trailing, idx)
			n--
			continue
		case *Moved:
			delete(old, int(d.OldPosition.(Index)))
		}
		delete(next, idx)
	}
	size := n + len(old) + len(trailing)
	if f.config.HideUnchangedProperties {
		size = len(next) + len(old)
	}
	f.size[len(f.size)-1] = size
	for i, j := 0, 0; i < len(array) || j < n; {
		f.tick()
		if d := old[i]; d != nil {
			switch x := d.(type) {
			case *Deleted:
				f.printRecursive(strconv.Itoa(i), x.Value, AsciiDeleted)
			case *Moved:
				f.printRecursive(strconv.Itoa(i), x.Value, AsciiDeleted)
			}
			i++
			continue
		}
		switch d := next[j].(type) {
		case *Added:
			f.printRecursive(strconv.Itoa(j), d.Value, AsciiAdded)
			j++
			continue
		case *Moved:
			f.printRecursive(strconv.Itoa(j), d.Value, AsciiAdded)
			j++
			continue
		}
		if !f.require(i < len(array) && j < n) {
			return
		}
		a, b := strconv.Itoa(i), strconv.Itoa(j)
		label := a
		if i != j && f.config.ShowArrayIndex {
			label += " -> " + b
		}
		f.processItem(array[i], next[j], label, a, b)
		i++
		j++
	}
	for k := len(trailing) - 1; k >= 0; k-- {
		idx := trailing[k]
		f.printRecursive(strconv.Itoa(idx), next[idx].(*Added).Value, AsciiAdded)
	}
}

func (f *asciiFormatter) processObject(object map[string]any, deltas []Delta) {
	byName := map[string]Delta{}
	var added []*Added
	for _, d := range deltas {
		pos, ok := f.positionOf(d).(Name)
		_, moved := d.(*Moved)
		name := string(pos)
		if !f.require(ok && !moved && byName[name] == nil) {
			continue
		}
		_, exists := object[name]
		a, add := d.(*Added)
		if !f.require(exists != add) {
			continue
		}
		byName[name] = d
		if add {
			added = append(added, a)
		}
	}
	if f.config.compact {
		size := len(object) + len(added)
		if f.config.HideUnchangedProperties {
			size = len(byName)
		}
		f.size[len(f.size)-1] = size
	}
	for _, name := range f.sortedKeys(object) {
		f.processItem(object[name], byName[name], name, name, name)
	}
	for _, d := range added {
		f.tick()
		f.printRecursive(d.Position.String(), d.Value, AsciiAdded)
	}
}

func (f *asciiFormatter) processItem(value any, delta Delta, label, old, next string) {
	f.tick()
	switch d := delta.(type) {
	case nil:
		if !f.config.HideUnchangedProperties {
			f.printRecursive(label, value, AsciiSame)
		}
	case *Deleted:
		f.printRecursive(old, d.Value, AsciiDeleted)
	case *Modified:
		if f.config.compact && f.compactStrings(old, next, d) {
			return
		}
		saved := f.size[len(f.size)-1]
		f.printRecursive(old, d.OldValue, AsciiDeleted)
		f.size[len(f.size)-1] = saved
		f.printRecursive(next, d.NewValue, AsciiAdded)
	case *Array, *Object:
		_, array := d.(*Array)
		_, isArray := value.([]any)
		_, isObject := value.(map[string]any)
		if !f.require(array && isArray || !array && isObject) {
			f.processItem(value, nil, label, old, next)
			return
		}
		open, close := "{", "}"
		if array {
			open, close = "[", "]"
		}
		f.newLine(AsciiSame)
		f.printKey(label)
		f.print(open)
		f.closeLine()
		if array {
			a := value.([]any)
			f.push(label, len(a), true)
			f.processArray(a, d.(*Array).Deltas)
		} else {
			o := value.(map[string]any)
			f.push(label, len(o), false)
			f.processObject(o, d.(*Object).Deltas)
		}
		f.pop()
		f.newLine(AsciiSame)
		f.print(close)
		f.printComma()
		f.closeLine()
	}
}

// Line-prefix markers emitted in column 0 of formatted diff output.
const (
	// AsciiSame marks unchanged lines and structural braces or brackets.
	AsciiSame = " "
	// AsciiAdded marks added lines.
	AsciiAdded = "+"
	// AsciiDeleted marks deleted lines.
	AsciiDeleted = "-"
)

// AsciiStyles maps line-prefix markers to ANSI SGR parameter codes (written as
// \x1b[<code>m ... \x1b[0m) when [Colored] is enabled. By default it styles
// [AsciiAdded] and [AsciiDeleted]; any marker present in the map (such as
// [AsciiSame]) is styled when [Colored] is set.
//
// Do not mutate AsciiStyles concurrently with formatting calls.
var AsciiStyles = map[string]string{
	AsciiAdded:   "30;42",
	AsciiDeleted: "30;41",
}

func (f *asciiFormatter) push(name string, size int, array bool) {
	f.path = append(f.path, name)
	f.size = append(f.size, size)
	f.inArray = append(f.inArray, array)
}

func (f *asciiFormatter) pop() {
	f.path = f.path[0 : len(f.path)-1]
	f.size = f.size[0 : len(f.size)-1]
	f.inArray = f.inArray[0 : len(f.inArray)-1]
}

func (f *asciiFormatter) addLineWith(marker string, value string) {
	f.newLine(marker)
	f.print(value)
	f.closeLine()
}
func (f *asciiFormatter) newLine(marker string) {
	f.tick()
	if f.started {
		f.print("\n")
	}
	f.started = true
	style, ok := AsciiStyles[marker]
	f.styled = f.config.Coloring && ok
	if f.styled {
		f.print("\x1b[" + style + "m")
	}
	f.print(marker)
	f.print(strings.Repeat("  ", min(len(f.path), 64)))
}
func (f *asciiFormatter) closeLine() {
	if f.styled {
		f.print("\x1b[0m")
	}
}
func (f *asciiFormatter) printKey(name string) {
	if !f.inArray[len(f.inArray)-1] {
		if f.config.compact && f.containsAny(name, "\r\n\\") {
			f.quoted(name)
			f.print(": ")
			return
		}
		f.print("\"")
		f.print(name)
		f.print("\": ")
	} else if f.config.ShowArrayIndex {
		f.print(name)
		f.print(": ")
	}
}
func (f *asciiFormatter) printComma() {
	i := len(f.size) - 1
	f.size[i]--
	if f.size[i] > 0 {
		f.print(",")
	}
}
func (f *asciiFormatter) printValue(value any) {
	switch v := value.(type) {
	case string:
		f.print("\"")
		f.print(v)
		f.print("\"")
	case nil:
		f.print("null")
	default:
		f.print(fmt.Sprintf("%#v", v))
	}
}
func (f *asciiFormatter) print(a string) {
	for len(a) > 0 {
		size := min(len(a), chunk)
		f.pollBytes(size)
		n, err := io.WriteString(f.w, a[:size])
		if err != nil {
			f.fail(err)
		}
		if n != size {
			f.fail(io.ErrShortWrite)
		}
		a = a[size:]
	}
}

func (f *asciiFormatter) printRecursive(name string, value any, marker string) {
	switch v := value.(type) {
	case map[string]any:
		f.newLine(marker)
		f.printKey(name)
		f.print("{")
		f.closeLine()

		size := len(v)
		f.push(name, size, false)

		keys := f.sortedKeys(v)
		for _, key := range keys {
			f.printRecursive(key, v[key], marker)
		}
		f.pop()

		f.newLine(marker)
		f.print("}")
		f.printComma()
		f.closeLine()

	case []any:
		f.newLine(marker)
		f.printKey(name)
		f.print("[")
		f.closeLine()

		size := len(v)
		f.push("", size, true)
		for idx, item := range v {
			f.printRecursive(strconv.Itoa(idx), item, marker)
		}
		f.pop()

		f.newLine(marker)
		f.print("]")
		f.printComma()
		f.closeLine()

	default:
		if text, ok := value.(string); ok && f.config.compact && f.containsAny(text, "\r\n") {
			f.block(marker, name, text, 0, 0)
			return
		}
		f.newLine(marker)
		f.printKey(name)
		f.printValue(value)
		f.printComma()
		f.closeLine()
	}
}

func (p *progress) sortedKeys(m map[string]any) (keys []string) {
	p.large(len(m))
	keys = make([]string, 0, len(m))
	for key := range m {
		p.tick()
		keys = append(keys, key)
	}
	if p.ctx == nil {
		sort.Strings(keys)
	} else {
		sort.Slice(keys, func(i, j int) bool {
			p.tick()
			a, b := keys[i], keys[j]
			for {
				n := min(len(a), len(b), chunk)
				p.pollBytes(n)
				if c := strings.Compare(a[:n], b[:n]); c != 0 {
					return c < 0
				}
				if n < chunk {
					return len(a) < len(b)
				}
				a, b = a[n:], b[n:]
			}
		})
	}
	return
}
