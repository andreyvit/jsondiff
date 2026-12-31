# <picture><source media="(prefers-color-scheme: dark)" srcset="_docs/mark-dark.svg"><source media="(prefers-color-scheme: light)" srcset="_docs/mark-light.svg"><img alt="" src="_docs/mark-light.svg" height="26"></picture> jsondiff

[![Go Reference](https://pkg.go.dev/badge/github.com/andreyvit/jsondiff.svg)](https://pkg.go.dev/github.com/andreyvit/jsondiff)
[![CI](https://github.com/andreyvit/jsondiff/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/andreyvit/jsondiff/actions/workflows/ci.yml)

Zero-dependency Go library for diffing decoded JSON (`map[string]any` and `[]any`) and formatting human-readable diffs. It uses linear-space array matching under a bounded work budget, supports cooperative `context.Context` cancellation, and includes opt-in compact formatting for multiline strings.

I derived this from [yudai/gojsondiff](https://github.com/yudai/gojsondiff) and [yudai/golcs](https://github.com/yudai/golcs) to strip out dependencies and extra machinery. It is presentation-only: there is no patch/apply engine, and the formatted output is for humans, not JSON parsers.

```go
before := map[string]any{"foo": 10, "bar": 20, "boz": 30}
after := map[string]any{"foo": 10, "bar": 42}

diff := jsondiff.CompareObjects(before, after)
fmt.Println(diff.Format(before))
```

```diff
 {
-  "bar": 20,
+  "bar": 42,
-  "boz": 30,
   "foo": 10
 }
```

## Install

```sh
go get github.com/andreyvit/jsondiff@latest
```

Requires Go 1.21+. Zero external dependencies.

## Comparing and formatting

- **Compare:** `CompareObjects` and `CompareArrays` return a non-nil `Diff` (empty when equal). `CompareObjectsContext` and `CompareArraysContext` poll `ctx` cooperatively (no background goroutines) and return `nil, ctx.Err()` when cancellation is observed; exhausting the internal array-matching budget falls back deterministically to a coarser complete diff with `err == nil`.
- **Format:** `diff.Format(before, opts...)` returns a string directly. `diff.FormatContext(ctx, before, opts...)` formats atomically (`"", err` on failure), and `diff.FormatTo(ctx, w, before, opts...)` streams chunks to `w` (wrap files/sockets in `bufio.Writer` and flush afterward, or wrap `w` to cap output bytes).

## Format options

Pass any `FormatOption` constants to `Format`, `FormatContext`, or `FormatTo`:

- `Colored`: wraps added and deleted lines in ANSI SGR color codes (`AsciiStyles`).
- `HideUnchangedProperties`: omits unchanged object fields and array elements.
- `ShowArrayIndex`: prefixes array items with 0-based indices, and labels unchanged or nested shifted items as `old -> new`.
- `CompactModifiedStrings`: displays multiline strings (including added, deleted, and unchanged values) and modified strings with a shared prefix or suffix over 256 runes as literal `|` gutter lines, eliding the shared run with `... [N unchanged chars omitted] ...` while keeping 40 runes of context and literal `<`, `>`, `&` (line-ending-only changes stay Go-quoted).

## Caveats

- **Pass `before` (`left`) when formatting:** `Format`, `FormatContext`, and `FormatTo` render the diff against the original left value, not `after`.
- **`encoding/json` decodes numbers as `float64`:** comparison checks concrete Go types, so `10` (`int`) and `10.0` (`float64`) diff as modified. Match numeric types (or use `json.Decoder.UseNumber`) before comparing.
- **Treat inputs and `Diff` as immutable:** returned deltas keep references into the input maps and slices. Do not mutate inputs or deltas while formatting or calling `Similarity()`.
- **Validation differs by formatter:** `FormatContext` and `FormatTo` validate delta types, positions, and input types (without comparing stored values against `left`); `Format` is lenient on mismatched deltas and panics only if `left` is neither `map[string]any` nor `[]any`.

See the [Go Reference on pkg.go.dev](https://pkg.go.dev/github.com/andreyvit/jsondiff) for the full API reference, delta types, and runnable examples.

## License

MIT. See [LICENSE](LICENSE).
