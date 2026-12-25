package main

import (
	"bufio"
	"io"
	"strings"
	"testing"
)

func TestSimulatedRuns(t *testing.T) {
	for _, args := range [][]string{
		{"info", "-simulate"},
		{"info", "-simulate", "-nfc"},
		{"sign", "-simulate"},
		{"sign", "-simulate", "-nfc"},
	} {
		var out strings.Builder
		if err := run(args, bufio.NewReader(strings.NewReader("1357\n")), &out, nil); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out.String())
		}
		if !strings.Contains(out.String(), "RESULT: PASS") {
			t.Fatalf("%v:\n%s", args, out.String())
		}
	}
}

func TestSimulatedWrongPIN(t *testing.T) {
	var out strings.Builder
	err := run([]string{"sign", "-simulate"}, bufio.NewReader(strings.NewReader("0000\n")), &out, nil)
	if err == nil || !strings.HasPrefix(err.Error(), "wrong_pin: ") {
		t.Fatalf("%v", err)
	}
}

func TestReadPINSources(t *testing.T) {
	typed := func() ([]byte, error) { return []byte("2468"), nil }
	for _, tt := range []struct {
		name      string
		simulated bool
		hidden    secretReader
		want      string
	}{
		{"real card in a terminal", false, typed, "2468"},
		{"simulated card in a terminal", true, typed, "2468"},
		{"simulated card with piped input", true, nil, "1357"},
		{"real card with piped input", false, nil, ""},
	} {
		got, err := readPIN(bufio.NewReader(strings.NewReader("1357\n")), io.Discard, tt.simulated, tt.hidden)
		if string(got) != tt.want || (err == nil) != (tt.want != "") {
			t.Errorf("%s: %q, %v", tt.name, got, err)
		}
	}
}

func TestMask(t *testing.T) {
	if got := mask("DNI12345678"); got != "DN*******78" {
		t.Fatal(got)
	}
	if got := mask("abc"); got != "***" {
		t.Fatal(got)
	}
}

func TestPickReader(t *testing.T) {
	two := []string{"ACS CCID USB Reader", "Another"}
	if n, err := pickReader(two, "acs"); err != nil || n != two[0] {
		t.Fatal(n, err)
	}
	for _, bad := range []struct {
		names []string
		match string
	}{{nil, ""}, {two, ""}, {two, "zzz"}} {
		if _, err := pickReader(bad.names, bad.match); err == nil {
			t.Errorf("%v %q: expected an error", bad.names, bad.match)
		}
	}
}
