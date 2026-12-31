package jsondiff_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/andreyvit/jsondiff"
)

func Example() {
	before := map[string]any{
		"foo": 10,
		"bar": 20,
		"boz": 30,
	}
	after := map[string]any{
		"foo": 10,
		"bar": 42,
	}
	diff := jsondiff.CompareObjects(before, after)
	fmt.Println(diff.Format(before))
	// Output: {
	// -  "bar": 20,
	// +  "bar": 42,
	// -  "boz": 30,
	//    "foo": 10
	//  }
}

func Example_arrays() {
	before := []any{
		"foo",
		"bar",
		"boz",
	}
	after := []any{
		"foo",
		"boz",
	}
	diff := jsondiff.CompareArrays(before, after)
	fmt.Println(diff.Format(before))
	// Output: [
	//    "foo",
	// -  "bar",
	//    "boz"
	//  ]
}

func ExampleCompareObjects() {
	before := map[string]any{
		"name":  "widget",
		"tags":  []any{"alpha", "beta"},
		"flags": map[string]any{"enabled": true},
	}
	after := map[string]any{
		"name":  "widget",
		"tags":  []any{"alpha", "gamma"},
		"flags": map[string]any{"enabled": false, "canary": true},
	}
	diff := jsondiff.CompareObjects(before, after)
	fmt.Println(diff.Format(before))
	// Output: {
	//    "flags": {
	// -    "enabled": true
	// +    "enabled": false
	// +    "canary": true
	//    },
	//    "name": "widget",
	//    "tags": [
	//      "alpha",
	// -    "beta"
	// +    "gamma"
	//    ]
	//  }
}

func ExampleCompareArrays() {
	before := []any{"a", "b", "c"}
	after := []any{"b", "c", "d"}
	diff := jsondiff.CompareArrays(before, after)
	fmt.Println(diff.Format(before))
	// Output: [
	// -  "a",
	//    "b",
	//    "c",
	// +  "d"
	//  ]
}

func ExampleCompareObjectsContext() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	before := map[string]any{"status": "draft", "version": float64(1)}
	after := map[string]any{"status": "live", "version": float64(2)}

	diff, err := jsondiff.CompareObjectsContext(ctx, before, after)
	if err != nil {
		fmt.Println("compare error:", err)
		return
	}
	out, err := diff.FormatContext(ctx, before)
	if err != nil {
		fmt.Println("format error:", err)
		return
	}
	fmt.Println(out)
	// Output: {
	// -  "status": "draft",
	// +  "status": "live",
	// -  "version": 1
	// +  "version": 2
	//  }
}

func ExampleDiff_FormatTo() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	before := map[string]any{"host": "localhost", "port": float64(8080)}
	after := map[string]any{"host": "localhost", "port": float64(9090)}

	diff, err := jsondiff.CompareObjectsContext(ctx, before, after)
	if err != nil {
		fmt.Println("compare error:", err)
		return
	}
	if err := diff.FormatTo(ctx, os.Stdout, before, jsondiff.HideUnchangedProperties); err != nil {
		fmt.Println("format error:", err)
		return
	}
	fmt.Println()
	// Output: {
	// -  "port": 8080,
	// +  "port": 9090,
	//  }
}

func ExampleFormatOption_hideUnchangedProperties() {
	before := map[string]any{
		"foo": 10,
		"bar": 20,
		"boz": 30,
	}
	after := map[string]any{
		"foo": 10,
		"bar": 42,
	}
	diff := jsondiff.CompareObjects(before, after)
	fmt.Println(diff.Format(before, jsondiff.HideUnchangedProperties))
	// Output: {
	// -  "bar": 20,
	// +  "bar": 42,
	// -  "boz": 30,
	//  }
}

func ExampleFormatOption_showArrayIndex() {
	before := []any{"alpha", "beta", "gamma"}
	after := []any{"zero", "alpha", "gamma"}

	diff := jsondiff.CompareArrays(before, after)
	fmt.Println(diff.Format(before, jsondiff.ShowArrayIndex))
	// Output: [
	// +  0: "zero",
	//    0 -> 1: "alpha",
	// -  1: "beta",
	//    2: "gamma"
	//  ]
}

func ExampleFormatOption_compactModifiedStrings() {
	prefix := strings.Repeat("log entry\n", 30)
	before := map[string]any{
		"body": prefix + "status: <draft>\nowner: sam & pat\n",
	}
	after := map[string]any{
		"body": prefix + "status: <live>\nowner: sam & pat\n",
	}

	diff := jsondiff.CompareObjects(before, after)
	fmt.Println(diff.Format(before, jsondiff.CompactModifiedStrings))
	// Output: {
	// -  "body": "
	// -    ... [269 unchanged chars omitted] ...
	// -    |
	// -    |log entry
	// -    |log entry
	// -    |log entry
	// -    |status: <draft>
	// -    |owner: sam & pat
	// -    |
	// -  "
	// +  "body": "
	// +    ... [269 unchanged chars omitted] ...
	// +    |
	// +    |log entry
	// +    |log entry
	// +    |log entry
	// +    |status: <live>
	// +    |owner: sam & pat
	// +    |
	// +  "
	//  }
}
