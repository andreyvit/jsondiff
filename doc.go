// Package jsondiff compares decoded JSON values (map[string]any and []any) and
// formats human-readable diffs with zero external dependencies.
//
// jsondiff is presentation-only: formatted output is designed for people reading
// logs, tests, or terminal output rather than JSON parsers, and the package does
// not provide a patch/apply engine.
//
// # Entry Points
//
// Compare decoded JSON values with [CompareObjects] and [CompareArrays], or
// their cancellable counterparts [CompareObjectsContext] and
// [CompareArraysContext].
//
// Render a [Diff] against the original left ("before") value with [Diff.Format],
// atomic [Diff.FormatContext], or streaming [Diff.FormatTo]. Formatting behavior
// is controlled by [FormatOption] values: [Colored], [HideUnchangedProperties],
// [ShowArrayIndex], and [CompactModifiedStrings].
//
// # Behavioral Contracts
//
// Bounded linear-space matching: array diffing uses linear-space longest common
// subsequence matching, move detection, and similarity alignment under a shared
// deterministic work budget. If huge inputs exhaust that budget, comparison falls
// back to coarser positional matching and still returns a complete [Diff] (with
// err == nil for the context variants).
//
// Cooperative cancellation: [CompareObjectsContext], [CompareArraysContext],
// [Diff.FormatContext], and [Diff.FormatTo] poll ctx cooperatively without
// spawning background goroutines. A nil context behaves like context.Background().
// If ctx is already done on entry or a poll observes cancellation, Compare*Context
// returns nil and ctx.Err() directly, [Diff.FormatContext] returns "" and
// ctx.Err(), and [Diff.FormatTo] returns ctx.Err() (potentially after writing a
// partial prefix to w).
//
// Immutability and concurrency: a [Diff] and its [Delta] values retain references
// to values from the input maps and slices. Treat inputs and returned diffs as
// immutable, including while formatting or calling [Delta.Similarity]. Immutable
// inputs and diffs are safe to format and score concurrently, provided
// [AsciiStyles] is not mutated concurrently.
//
// Numeric types: comparison checks concrete Go types. Because encoding/json
// unmarshals JSON numbers into float64 by default (or json.Number with
// Decoder.UseNumber), an int and a float64 with the same numeric value compare as
// [Modified].
//
// Validation: [Diff.Format] ignores incompatible deltas (while still rendering
// filtered out-of-range array additions) and panics if left is neither
// map[string]any nor []any. Use [Diff.FormatContext] or [Diff.FormatTo] to
// validate delta types, positions, and input types (without comparing stored
// values such as Modified.OldValue against left) and receive an error instead.
package jsondiff
