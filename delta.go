package jsondiff

// Delta represents an atomic difference between two decoded JSON values.
//
// Object deltas use [Name] positions. Array deltas use [Index] positions:
// the old index for [*Deleted], the new index for [*Added], [*Modified],
// [*Object], and [*Array], and both indices for [*Moved].
type Delta interface {
	// Similarity computes a finite heuristic similarity score in [0, 1] on demand,
	// where higher scores indicate greater similarity. A score of 1 does not prove
	// equality (for example, adjacent float64 values can round to 1).
	Similarity() float64

	// PositionMatches reports whether the delta applies at pos.
	// For [*Moved], it matches NewPosition.
	PositionMatches(pos Position) bool
}

// Added represents an object property or array element present only in the right
// value. For arrays, Position is the [Index] in the right slice.
type Added struct {
	Position Position
	Value    any
}

// NewAdded returns an [Added] delta at position carrying value.
func NewAdded(position Position, value any) *Added {
	return &Added{position, value}
}

// Similarity returns 0 because an added value has no left counterpart.
func (*Added) Similarity() float64 {
	return 0
}

// PositionMatches reports whether d.Position equals pos.
func (d *Added) PositionMatches(pos Position) bool {
	return d.Position == pos
}

// Deleted represents an object property or array element present only in the left
// value. For arrays, Position is the [Index] in the left slice.
type Deleted struct {
	Position Position
	Value    any
}

// NewDeleted returns a [Deleted] delta at position carrying value.
func NewDeleted(position Position, value any) *Deleted {
	return &Deleted{position, value}
}

// Similarity returns 0 because a deleted value has no right counterpart.
func (Deleted) Similarity() float64 {
	return 0
}

// PositionMatches reports whether d.Position equals pos.
func (d *Deleted) PositionMatches(pos Position) bool {
	return d.Position == pos
}

// Modified represents an object property or array element whose value or concrete
// Go type changed from OldValue to NewValue. For arrays, Position is the [Index]
// in the right slice.
type Modified struct {
	Position Position
	OldValue any
	NewValue any
}

// NewModified returns a [Modified] delta at position recording oldValue and newValue.
func NewModified(position Position, oldValue, newValue any) *Modified {
	return &Modified{position, oldValue, newValue}
}

// Similarity computes a finite score in [0, 1] on demand from OldValue and
// NewValue. Mismatched types score 0.3; matching types score in [0.6, 1.0],
// refined by string or float64 similarity under the default work budget.
func (d *Modified) Similarity() float64 {
	return similarity(newState(), d)
}

// PositionMatches reports whether d.Position equals pos.
func (d *Modified) PositionMatches(pos Position) bool {
	return d.Position == pos
}

// Moved represents an equal array element matched out of order whose index
// changed from OldPosition in the left slice to NewPosition in the right slice.
// An equal element shifted only by insertion or deletion produces no [Moved].
type Moved struct {
	OldPosition Position
	NewPosition Position
	Value       any
}

// NewMoved returns a [Moved] delta from oldPosition to newPosition carrying value.
func NewMoved(oldPosition Position, newPosition Position, value any) *Moved {
	return &Moved{oldPosition, newPosition, value}
}

// Similarity computes a finite score in [0, 1] on demand from the ratio of
// OldPosition and NewPosition when both are [Index] values, and returns 0
// otherwise.
func (d *Moved) Similarity() float64 {
	return similarity(newState(), d)
}

// PositionMatches reports whether d.NewPosition equals pos.
func (d *Moved) PositionMatches(pos Position) bool {
	return d.NewPosition == pos
}

// Object represents a nested JSON object with child Deltas. When the parent is
// an array, Position is the [Index] in the right slice.
type Object struct {
	Position Position
	Deltas   []Delta
}

// NewObject returns an [Object] delta at position with child deltas.
func NewObject(position Position, deltas []Delta) *Object {
	return &Object{position, deltas}
}

// Similarity computes a finite score in [0, 1] on demand by averaging the
// similarity of d.Deltas, or returns 1 if d.Deltas is empty.
func (d *Object) Similarity() float64 {
	return similarity(newState(), d)
}

// PositionMatches reports whether d.Position equals pos.
func (d *Object) PositionMatches(pos Position) bool {
	return d.Position == pos
}

// Array represents a nested JSON array with child Deltas. When the parent is an
// array, Position is the [Index] in the right slice.
type Array struct {
	Position Position
	Deltas   []Delta
}

// NewArray returns an [Array] delta at position with child deltas.
func NewArray(position Position, deltas []Delta) *Array {
	return &Array{position, deltas}
}

// Similarity computes a finite score in [0, 1] on demand by averaging the
// similarity of d.Deltas, or returns 1 if d.Deltas is empty.
func (d *Array) Similarity() float64 {
	return similarity(newState(), d)
}

// PositionMatches reports whether d.Position equals pos.
func (d *Array) PositionMatches(pos Position) bool {
	return d.Position == pos
}
