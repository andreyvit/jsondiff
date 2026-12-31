package jsondiff

import "strconv"

// Position identifies where a [Delta] applies within a JSON object ([Name]) or
// array ([Index]).
type Position interface {
	// String returns the property name or decimal array index.
	String() (name string)

	// Equal reports whether the receiver equals another. Built-in implementations
	// ([Name] and [Index]) panic if another has a different concrete type.
	Equal(another Position) bool

	// CompareTo reports whether the receiver sorts before another. Built-in
	// implementations ([Name] and [Index]) panic if another has a different
	// concrete type.
	CompareTo(another Position) bool
}

// Name is a [Position] identifying a property name in a JSON object.
type Name string

// String returns the property name as a string.
func (n Name) String() (name string) {
	return string(n)
}

// Equal reports whether n equals another. It panics if another is not a [Name].
func (n Name) Equal(another Position) bool {
	return n == another.(Name)
}

// CompareTo reports whether n is lexicographically less than another. It panics
// if another is not a [Name].
func (n Name) CompareTo(another Position) bool {
	return n < another.(Name)
}

// Index is a [Position] identifying a 0-based element index in a JSON array.
type Index int

// String returns the decimal representation of i.
func (i Index) String() string {
	return strconv.Itoa(int(i))
}

// Equal reports whether i equals another. It panics if another is not an [Index].
func (i Index) Equal(another Position) bool {
	return i == another.(Index)
}

// CompareTo reports whether i is less than another. It panics if another is not
// an [Index].
func (i Index) CompareTo(another Position) bool {
	return i < another.(Index)
}
