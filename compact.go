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
		_, size := utf8.DecodeRuneInString(a[i:])
		_, otherSize := utf8.DecodeRuneInString(b[i:])
		if size != otherSize || a[i:i+size] != b[i:i+size] {
			break
		}
		f.pollBytes(size + otherSize)
		i += size
		prefix++
	}
	// A shared CR can be half of a CRLF on just one side.
	start := i
	if start > 0 && a[start-1] == '\r' {
		start--
	}
	if (i < len(a) || i < len(b)) && f.sameLines(a[start:], b[start:]) {
		f.escaped(AsciiDeleted, old, a)
		f.size[len(f.size)-1]++
		f.escaped(AsciiAdded, next, b)
		return true
	}
	j, suffix := 0, 0
	for j < min(len(a), len(b))-i {
		_, size := utf8.DecodeLastRuneInString(a[:len(a)-j])
		_, otherSize := utf8.DecodeLastRuneInString(b[:len(b)-j])
		if size != otherSize || a[len(a)-j-size:len(a)-j] != b[len(b)-j-size:len(b)-j] {
			break
		}
		f.pollBytes(size + otherSize)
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
	if prefix == 0 && suffix == 0 && !f.containsAny(a, "\r\n") && !f.containsAny(b, "\r\n") {
		return false
	}
	f.block(AsciiDeleted, old, a[i:len(a)-j], prefix, suffix)
	f.size[len(f.size)-1]++
	f.block(AsciiAdded, next, b[i:len(b)-j], prefix, suffix)
	return true
}

func (f *asciiFormatter) containsAny(text, chars string) bool {
	for len(text) > 0 {
		n := min(len(text), chunk)
		f.pollBytes(n)
		if strings.ContainsAny(text[:n], chars) {
			return true
		}
		text = text[n:]
	}
	return false
}

func (f *asciiFormatter) block(marker, key, text string, prefix, suffix int) {
	f.newLine(marker)
	f.printKey(key)
	f.print(`"`)
	f.closeLine()
	f.push("", 0, false)
	omitted := func(n int) {
		if n > 0 {
			f.addLineWith(marker, "... ["+strconv.Itoa(n)+" unchanged chars omitted] ...")
		}
	}
	omitted(prefix)
	for {
		f.newLine(marker)
		f.print("|")
		for len(text) > 0 {
			n := min(len(text), chunk)
			if i := strings.IndexAny(text[:n], "\r\n"); i >= 0 {
				f.print(text[:i])
				text = text[i:]
				break
			}
			f.print(text[:n])
			text = text[n:]
		}
		f.closeLine()
		if len(text) == 0 {
			break
		}
		_, text = nextByte(text)
	}
	omitted(suffix)
	f.pop()
	f.newLine(marker)
	f.print(`"`)
	f.printComma()
	f.closeLine()
}

func nextByte(s string) (byte, string) {
	if s[0] == '\r' {
		return '\n', strings.TrimPrefix(s[1:], "\n")
	}
	return s[0], s[1:]
}

func (f *asciiFormatter) sameLines(a, b string) bool {
	for len(a) > 0 && len(b) > 0 {
		f.tick()
		x, left := nextByte(a)
		y, right := nextByte(b)
		if x != y {
			return false
		}
		a, b = left, right
	}
	return len(a) == len(b)
}

func (f *asciiFormatter) escaped(marker, key, text string) {
	f.newLine(marker)
	f.printKey(key)
	f.quoted(text)
	f.printComma()
	f.closeLine()
}

// Quote bounded chunks without splitting UTF-8 sequences.
func (f *asciiFormatter) quoted(text string) {
	f.print(`"`)
	for len(text) > 0 {
		n := min(len(text), chunk)
		for k := 0; k < 3 && n < len(text) && !utf8.RuneStart(text[n]); k++ {
			n--
		}
		q := strconv.Quote(text[:n])
		f.print(q[1 : len(q)-1])
		text = text[n:]
	}
	f.print(`"`)
}
