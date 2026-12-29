package jsondiff

import (
	"bytes"
	"fmt"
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
)

func (diff Diff) Format(left any, opts ...FormatOption) string {
	f := asciiFormatter{left: left}
	for _, opt := range opts {
		switch opt {
		case ShowArrayIndex:
			f.config.ShowArrayIndex = true
		case Colored:
			f.config.Coloring = true
		case HideUnchangedProperties:
			f.config.HideUnchangedProperties = true
		}
	}
	if v, ok := f.left.(map[string]any); ok {
		f.formatObject(v, diff)
	} else if v, ok := f.left.([]any); ok {
		f.formatArray(v, diff)
	} else {
		panic(fmt.Errorf("expected map[string]any or []any, got %T",
			f.left))
	}
	return strings.TrimRight(f.buffer.String(), "\n")
}

type asciiFormatter struct {
	left    any
	config  asciiFormatterConfig
	buffer  bytes.Buffer
	path    []string
	size    []int
	inArray []bool
	line    *asciiLine
}

type asciiFormatterConfig struct {
	ShowArrayIndex          bool
	Coloring                bool
	HideUnchangedProperties bool
}

type asciiLine struct {
	marker string
	indent int
	buffer *bytes.Buffer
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

func positionOf(delta Delta) Position {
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
	panic("unknown delta")
}

func (f *asciiFormatter) processArray(array []any, deltas []Delta) {
	old, next := map[int]Delta{}, map[int]Delta{}
	n := len(array)
	for _, delta := range deltas {
		idx := int(positionOf(delta).(Index))
		switch d := delta.(type) {
		case *Deleted:
			old[idx] = d
			n--
			continue
		case *Added:
			n++
		case *Moved:
			old[int(d.OldPosition.(Index))] = d
		}
		next[idx] = delta
	}
	for i, j := 0, 0; i < len(array) || j < n; {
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
		if _, ok := d.(*Added); ok {
			continue
		}
		name := string(positionOf(d).(Name))
		byName[name] = append(byName[name], d)
	}
	for _, name := range sortedKeys(object) {
		ds := byName[name]
		if len(ds) == 0 {
			f.processItem(object[name], nil, name, name, name)
		}
		for _, d := range ds {
			f.processItem(object[name], d, name, name, name)
		}
	}
	for _, delta := range deltas {
		if d, ok := delta.(*Added); ok {
			f.printRecursive(d.Position.String(), d.Value, AsciiAdded)
		}
	}
}

func (f *asciiFormatter) processItem(value any, delta Delta, label, old, next string) {
	switch d := delta.(type) {
	case nil:
		if !f.config.HideUnchangedProperties {
			f.printRecursive(label, value, AsciiSame)
		}
	case *Deleted:
		f.printRecursive(old, d.Value, AsciiDeleted)
	case *Modified:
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
	f.line = &asciiLine{
		marker: marker,
		indent: len(f.path),
		buffer: bytes.NewBufferString(value),
	}
	f.closeLine()
}

func (f *asciiFormatter) newLine(marker string) {
	f.line = &asciiLine{
		marker: marker,
		indent: len(f.path),
		buffer: bytes.NewBuffer([]byte{}),
	}
}

func (f *asciiFormatter) closeLine() {
	style, ok := AsciiStyles[f.line.marker]
	if f.config.Coloring && ok {
		f.buffer.WriteString("\x1b[" + style + "m")
	}

	f.buffer.WriteString(f.line.marker)
	for n := 0; n < min(64, f.line.indent); n++ {
		f.buffer.WriteString("  ")
	}
	f.buffer.Write(f.line.buffer.Bytes())

	if f.config.Coloring && ok {
		f.buffer.WriteString("\x1b[0m")
	}

	f.buffer.WriteRune('\n')
}

func (f *asciiFormatter) printKey(name string) {
	if !f.inArray[len(f.inArray)-1] {
		fmt.Fprintf(f.line.buffer, `"%s": `, name)
	} else if f.config.ShowArrayIndex {
		fmt.Fprintf(f.line.buffer, `%s: `, name)
	}
}

func (f *asciiFormatter) printComma() {
	f.size[len(f.size)-1]--
	if f.size[len(f.size)-1] > 0 {
		f.line.buffer.WriteRune(',')
	}
}

func (f *asciiFormatter) printValue(value any) {
	switch value.(type) {
	case string:
		fmt.Fprintf(f.line.buffer, `"%s"`, value)
	case nil:
		f.line.buffer.WriteString("null")
	default:
		fmt.Fprintf(f.line.buffer, `%#v`, value)
	}
}

func (f *asciiFormatter) print(a string) {
	f.line.buffer.WriteString(a)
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

		keys := sortedKeys(v)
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

func sortedKeys(m map[string]any) (keys []string) {
	keys = make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return
}
