// Package apdu builds ISO/IEC 7816-4 command APDUs and parses responses.
package apdu

import (
	"errors"
	"fmt"
)

// NoLe marks a command without an Le field.
const NoLe = -1

// Command is a command APDU. Short and extended lengths are supported.
type Command struct {
	CLA, INS, P1, P2 byte
	Data             []byte
	// Le is the expected response length: NoLe for none, 0 or 256 for up to
	// 256 bytes, and above 256 (up to 65536) for an extended Le.
	Le int
}

// Bytes encodes the command. It uses the extended format only when Le asks
// for more than 256 bytes; command data is limited to 255 bytes, which is all
// the identity card needs.
func (c Command) Bytes() ([]byte, error) {
	if len(c.Data) > 255 {
		return nil, fmt.Errorf("apdu: data too long (%d bytes)", len(c.Data))
	}
	if c.Le < NoLe || c.Le > 65536 {
		return nil, fmt.Errorf("apdu: invalid Le %d", c.Le)
	}
	b := []byte{c.CLA, c.INS, c.P1, c.P2}
	extended := c.Le > 256
	if len(c.Data) > 0 {
		if extended {
			b = append(b, 0x00, 0x00)
		}
		b = append(b, byte(len(c.Data))) // #nosec G115 -- at most 255, checked above
		b = append(b, c.Data...)
	}
	switch {
	case c.Le == NoLe:
	case extended:
		if len(c.Data) == 0 {
			b = append(b, 0x00)
		}
		b = append(b, byte(c.Le>>8), byte(c.Le)) // #nosec G115 -- 65536 is meant to encode as 0000
	default:
		b = append(b, byte(c.Le)) // #nosec G115 -- 256 is meant to encode as 00
	}
	return b, nil
}

// Response is a parsed response APDU.
type Response struct {
	Data []byte
	SW   uint16
}

// SW1 returns the first status byte.
func (r Response) SW1() byte { return byte(r.SW >> 8) }

// SW2 returns the second status byte.
func (r Response) SW2() byte { return byte(r.SW & 0xFF) } // #nosec G115 -- masked to one byte

// OK reports whether the status word is 90 00.
func (r Response) OK() bool { return r.SW == 0x9000 }

// ParseResponse splits a raw response into data and status word.
func ParseResponse(raw []byte) (Response, error) {
	if len(raw) < 2 {
		return Response{}, errors.New("apdu: response shorter than 2 bytes")
	}
	n := len(raw) - 2
	data := make([]byte, n)
	copy(data, raw[:n])
	return Response{Data: data, SW: uint16(raw[n])<<8 | uint16(raw[n+1])}, nil
}

// StatusError describes a status word the caller did not expect.
type StatusError struct {
	Op string
	SW uint16
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s: card answered %04X", e.Op, e.SW)
}
