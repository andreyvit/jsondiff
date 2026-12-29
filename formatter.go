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

// FormatOption can be passed to Diff.Format. Treat these as opaque, i.e. don't rely on the underlying type or values of FormatOptions.
type FormatOption int

const (
	ShowArrayIndex FormatOption = iota
	Colored
	HideUnchangedProperties
	// CompactModifiedStrings displays multiline or abbreviated string changes
	// as literal | lines. Join their contents with newlines. A final empty |
	// line represents a trailing newline. Trailing spaces and carriage returns
	// are preserved but may be invisible. Shared runs longer than 256 runes
	// at either end retain 40 runes next to the change.
	CompactModifiedStrings
)

func (diff Diff) Format(left any, opts ...FormatOption) string {
	out, err := diff.FormatContext(nil, left, opts...)
	if err != nil {
		panic(err)
	}
	return out
}

// FormatContext formats a diff atomically, returning an empty string on error.
func (diff Diff) FormatContext(ctx context.Context, left any, opts ...FormatOption) (string, error) {
	var b strings.Builder
	if err := diff.FormatTo(ctx, &b, left, opts...); err != nil {
		return "", err
	}
	return b.String(), nil
}

// FormatTo streams a diff to w. Errors can leave a partial prefix in w.
// A nil context is equivalent to context.Background().
func (diff Diff) FormatTo(ctx context.Context, w io.Writer, left any, opts ...FormatOption) (err error) {
	f := asciiFormatter{w: w}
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

func (f *asciiFormatter) require(ok bool) {
	if !ok {
		f.fail(errors.New("invalid diff or mismatched input"))
	}
}
func (f *asciiFormatter) positionOf(delta Delta) Position {
	f.tick()
	f.require(delta != nil && !(reflect.ValueOf(delta).Kind() == reflect.Pointer && reflect.ValueOf(delta).IsNil()))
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
	f.fail(errors.New("unknown delta"))
	return nil
}

func (f *asciiFormatter) processArray(array []any, deltas []Delta) {
	old, next := map[int]Delta{}, map[int]Delta{}
	n := len(array)
	for _, delta := range deltas {
		pos, ok := f.positionOf(delta).(Index)
		f.require(ok && pos >= 0)
		idx := int(pos)
		switch d := delta.(type) {
		case *Deleted:
			f.require(idx < len(array) && old[idx] == nil)
			old[idx] = d
			n--
			continue
		case *Added:
			n++
		case *Moved:
			src, ok := d.OldPosition.(Index)
			f.require(ok && src >= 0 && int(src) < len(array) && old[int(src)] == nil)
			old[int(src)] = d
		}
		f.require(next[idx] == nil)
		next[idx] = delta
	}
	for idx := range next {
		f.tick()
		f.require(idx < n)
	}
	for i, j := 0, 0; i < len(array) || j < n; {
		f.tick()
		if d := old[i]; d != nil {
			f.printRecursive(strconv.Itoa(i), array[i], AsciiDeleted)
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
		f.require(i < len(array) && j < n)
		a, b := strconv.Itoa(i), strconv.Itoa(j)
		label := a
		if i != j && f.config.ShowArrayIndex {
			label += " -> " + b
		}
		f.processItem(array[i], next[j], label, a, b)
		i++
		j++
	}
}

func (f *asciiFormatter) processObject(object map[string]any, deltas []Delta) {
	byName := map[string][]Delta{}
	for _, d := range deltas {
		pos, ok := f.positionOf(d).(Name)
		_, moved := d.(*Moved)
		f.require(ok && !moved)
		if _, ok := d.(*Added); ok {
			continue
		}
		name := string(pos)
		_, ok = object[name]
		f.require(ok)
		byName[name] = append(byName[name], d)
	}
	for _, name := range f.sortedKeys(object) {
		ds := byName[name]
		if len(ds) == 0 {
			f.processItem(object[name], nil, name, name, name)
		}
		for _, d := range ds {
			f.processItem(object[name], d, name, name, name)
		}
	}
	for _, delta := range deltas {
		f.tick()
		if d, ok := delta.(*Added); ok {
			f.printRecursive(d.Position.String(), d.Value, AsciiAdded)
		}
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
			f.size[len(f.size)-1]--
			return
		}
		saved := f.size[len(f.size)-1]
		f.printRecursive(old, d.OldValue, AsciiDeleted)
		f.size[len(f.size)-1] = saved
		f.printRecursive(next, d.NewValue, AsciiAdded)
	case *Array, *Object:
		_, array := d.(*Array)
		open, close := "{", "}"
		if array {
			open, close = "[", "]"
		}
		f.newLine(AsciiSame)
		f.printKey(label)
		f.print(open)
		f.closeLine()
		if array {
			a, ok := value.([]any)
			f.require(ok)
			f.push(label, len(a), true)
			f.processArray(a, d.(*Array).Deltas)
		} else {
			o, ok := value.(map[string]any)
			f.require(ok)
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

const (
	AsciiSame    = " "
	AsciiAdded   = "+"
	AsciiDeleted = "-"
)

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
	const chunk = 16 << 10
	large := len(a) >= chunk
	for len(a) > 0 {
		if large {
			f.check()
		}
		size := min(len(a), chunk)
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
	if p.ctx == nil || len(keys) < 64 {
		sort.Strings(keys)
	} else {
		sort.Slice(keys, func(i, j int) bool { p.tick(); return keys[i] < keys[j] })
	}
	return
}
