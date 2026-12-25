package apdu

import (
	"bytes"
	"testing"
)

func TestCommandBytes(t *testing.T) {
	tests := []struct {
		name string
		cmd  Command
		want []byte
	}{
		{"header only", Command{INS: 0x20, P2: 0x11, Le: NoLe}, []byte{0, 0x20, 0, 0x11}},
		{"short data", Command{INS: 0xA4, Data: []byte{1, 2}, Le: NoLe}, []byte{0, 0xA4, 0, 0, 2, 1, 2}},
		{"le 256", Command{INS: 0xB0, Le: 256}, []byte{0, 0xB0, 0, 0, 0}},
		{"extended le, no data", Command{INS: 0x2A, P1: 0x9E, P2: 0x9A, Le: 65536}, []byte{0, 0x2A, 0x9E, 0x9A, 0, 0, 0}},
		{"extended le with data", Command{INS: 0x2A, Data: []byte{7}, Le: 512}, []byte{0, 0x2A, 0, 0, 0, 0, 1, 7, 2, 0}},
	}
	for _, tt := range tests {
		got, err := tt.cmd.Bytes()
		if err != nil || !bytes.Equal(got, tt.want) {
			t.Errorf("%s: got % X, %v; want % X", tt.name, got, err, tt.want)
		}
	}
}

func TestCommandBytesRejects(t *testing.T) {
	for _, c := range []Command{{Data: make([]byte, 256)}, {Le: -2}, {Le: 65537}} {
		if _, err := c.Bytes(); err == nil {
			t.Errorf("%+v: expected an error", c)
		}
	}
}

func TestParseResponse(t *testing.T) {
	r, err := ParseResponse([]byte{1, 2, 0x90, 0x00})
	if err != nil || !r.OK() || !bytes.Equal(r.Data, []byte{1, 2}) {
		t.Fatalf("%+v, %v", r, err)
	}
	if _, err := ParseResponse([]byte{0x90}); err == nil {
		t.Fatal("expected an error")
	}
}
