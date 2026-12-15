package main

import (
	"reflect"
	"testing"
)

func TestNormalizeArgsMovesTargetsLast(t *testing.T) {
	got := normalizeArgs([]string{"targets.txt", "--workers", "16"})
	want := []string{"--workers", "16", "targets.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizeArgs = %v, want %v", got, want)
	}
}

func TestNormalizeArgsKeepsInlineValues(t *testing.T) {
	got := normalizeArgs([]string{"targets.txt", "--timeout=500ms", "--format", "json"})
	want := []string{"--timeout=500ms", "--format", "json", "targets.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizeArgs = %v, want %v", got, want)
	}
}

func TestNormalizeArgsHandlesOnlyTargets(t *testing.T) {
	got := normalizeArgs([]string{"targets.txt"})
	want := []string{"targets.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizeArgs = %v, want %v", got, want)
	}
}
