package main

import (
	"io"
	"strings"
	"testing"
)

func TestPipedActions(t *testing.T) {
	read := actionReader(strings.NewReader(" A \nso\no\n"), io.Discard)
	for _, want := range []string{"a", "so", "o", "q"} {
		if got, err := read("> "); err != nil || got != want {
			t.Fatalf("read action: got %q, %v; want %q", got, err, want)
		}
	}
}

func TestReadKey(t *testing.T) {
	for input, want := range map[string]string{
		"a": "a", "S": "s", "d": "d", "O": "o", "q": "q",
		"\x03": "q", "\x04": "q", "": "q",
		"\x1b[A\x1b[D\x1bOD\x1b[1;5Ds": "s",
		"?\r\na":                       "a",
	} {
		if got, err := readKey(strings.NewReader(input)); err != nil || got != want {
			t.Errorf("readKey(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
}
