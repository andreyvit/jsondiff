package jsondiff

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Compare original bytes as well as rune boundaries. Two invalid bytes
// can decode to the same replacement rune without being identical.
func (f *asciiFormatter) compactStrings(old, next string, d *Modified) bool {
	a, ok := d.OldValue.(string)
	b, other := d.NewValue.(string)
	if !ok || !other {
		return false
	}
	i, prefix := 0, 0
	for i < min(len(a), len(b)) {
		f.tick()
		_, size := utf8.DecodeRuneInString(a[i:])
		_, otherSize := utf8.DecodeRuneInString(b[i:])
		if size != otherSize || a[i:i+size] != b[i:i+size] {
			break
		}
		i += size
		prefix++
	}
	j, suffix := 0, 0
	for j < min(len(a), len(b))-i {
		f.tick()
		_, size := utf8.DecodeLastRuneInString(a[:len(a)-j])
		_, otherSize := utf8.DecodeLastRuneInString(b[:len(b)-j])
		if size != otherSize || a[len(a)-j-size:len(a)-j] != b[len(b)-j-size:len(b)-j] {
			break
		}
		j += size
		suffix++
	}
	if prefix <= 256 {
		i, prefix = 0, 0
	} else {
		for k := 0; k < 40; k++ {
			_, size := utf8.DecodeLastRuneInString(a[:i])
			i -= size
		}
		prefix -= 40
	}
	if suffix <= 256 {
		j, suffix = 0, 0
	} else {
		for k := 0; k < 40; k++ {
			_, size := utf8.DecodeRuneInString(a[len(a)-j:])
			j -= size
		}
		suffix -= 40
	}
	if prefix == 0 && suffix == 0 && !f.multiline(a) && !f.multiline(b) {
		return false
	}
	f.block(AsciiDeleted, old, a[i:len(a)-j], prefix, suffix)
	f.block(AsciiAdded, next, b[i:len(b)-j], prefix, suffix)
	return true
}

func (f *asciiFormatter) multiline(text string) bool {
	for len(text) > 0 {
		n := min(len(text), 16<<10)
		f.large(n)
		if strings.Contains(text[:n], "\n") {
			return true
		}
		text = text[n:]
	}
	return false
}

func (f *asciiFormatter) block(marker, key, text string, prefix, suffix int) {
	array := f.inArray[len(f.inArray)-1]
	if !array || f.config.ShowArrayIndex {
		f.newLine(marker)
		if array {
			f.print(key)
		} else {
			f.print("\"")
			f.print(key)
			f.print("\"")
		}
		f.print(":")
		f.closeLine()
	}
	omitted := func(n int) {
		if n > 0 {
			f.addLineWith(marker, "... ["+strconv.Itoa(n)+" chars omitted] ...")
		}
	}
	omitted(prefix)
	for {
		f.newLine(marker)
		f.print("|")
		for len(text) > 16<<10 && !strings.Contains(text[:16<<10], "\n") {
			f.print(text[:16<<10])
			text = text[16<<10:]
		}
		line, rest, more := strings.Cut(text, "\n")
		f.print(line)
		f.closeLine()
		if !more {
			break
		}
		text = rest
	}
	omitted(suffix)
}
