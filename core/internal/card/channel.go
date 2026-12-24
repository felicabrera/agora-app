// Package card speaks to the identification application of the Uruguayan
// identity card, either in the clear (contact reader) or through the secure
// messaging set up by PACE (NFC).
package card

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/gmrtd/gmrtd/iso7816"

	"github.com/felicabrera/agora-app/core/internal/apdu"
)

// Transmitter sends one command APDU to the card and returns the response
// data followed by the status word.
type Transmitter interface {
	Transceive(command []byte) ([]byte, error)
}

// Channel sends commands to the card and returns its answers.
type Channel interface {
	Send(c apdu.Command) (apdu.Response, error)
}

// maxChain bounds how many GET RESPONSE rounds are followed.
const maxChain = 64

// Plain is a channel with no secure messaging, for the contact interface.
type Plain struct{ T Transmitter }

// Send transmits a command, following the T=0 helpers 6Cxx (wrong Le) and
// 61xx (more data).
func (p Plain) Send(c apdu.Command) (apdu.Response, error) {
	raw, err := c.Bytes()
	if err != nil {
		return apdu.Response{}, err
	}
	// The encoded command may hold the PIN.
	defer wipe(raw)
	resp, err := transmit(p.T, raw)
	if err != nil {
		return apdu.Response{}, err
	}
	// A wrong Le is only resent for reads: a command that carries data (the
	// PIN among them) is never sent twice.
	if resp.SW1() == 0x6C && len(c.Data) == 0 && c.Le != apdu.NoLe {
		c.Le = int(resp.SW2())
		if c.Le == 0 {
			c.Le = 256
		}
		again, err := c.Bytes()
		if err != nil {
			return apdu.Response{}, err
		}
		if resp, err = transmit(p.T, again); err != nil {
			return apdu.Response{}, err
		}
	}
	return getResponse(p.T, resp)
}

// Secure is a channel protected with the secure messaging session that PACE
// set up.
type Secure struct {
	T      Transmitter
	SM     *iso7816.SecureMessaging
	broken bool
}

// ErrDebugLogging is returned instead of sending a PIN while debug logging is
// enabled: the PACE library writes commands to the debug log before they are
// protected.
var ErrDebugLogging = errors.New("debug logging is enabled, so the PIN will not be sent")

// ErrUnprotected is returned for an answer that secure messaging does not
// vouch for: anything between the reader and the chip could have written it.
var ErrUnprotected = errors.New("the card's answer is not protected, so it cannot be trusted: start a new session")

var errBroken = errors.New("the secure channel to the card is no longer usable: start a new session")

// insVerify is the instruction byte of VERIFY, the command that carries the PIN.
const insVerify = 0x20

// Send protects the command, transmits it and checks the card's answer.
//
// Commands go through SM.Encode directly and never through the library's
// NfcSession, which keeps every plain command, PIN included, in an in-memory
// log.
func (s *Secure) Send(c apdu.Command) (apdu.Response, error) {
	if s.broken {
		return apdu.Response{}, errBroken
	}
	if c.INS == insVerify && len(c.Data) > 0 && slog.Default().Enabled(context.Background(), slog.LevelDebug) {
		return apdu.Response{}, ErrDebugLogging
	}
	le := c.Le
	switch le {
	case apdu.NoLe:
		le = 0
	case 0:
		le = 256
	}
	protected, err := s.SM.Encode(iso7816.NewCApdu(c.CLA, c.INS, c.P1, c.P2, c.Data, le))
	if err != nil {
		s.broken = true
		return apdu.Response{}, fmt.Errorf("protecting the command: %w", err)
	}
	resp, err := transmit(s.T, protected.Encode())
	if err == nil {
		resp, err = getResponse(s.T, resp)
	}
	if err != nil {
		s.broken = true
		return apdu.Response{}, err
	}
	// An answer with no data carries no MAC, so its status is never taken for
	// the card's: not a success, a try counter or a blocked PIN. The one
	// exception is 6700 (wrong length), which a chip sends before it reads the
	// protected command, and which only makes the caller ask for less.
	if len(resp.Data) == 0 {
		if resp.SW == swWrongLength {
			// Let the library undo its counter so that the retry stays in
			// step with the card.
			_, _ = s.SM.Decode([]byte{resp.SW1(), resp.SW2()})
			return resp, nil
		}
		s.broken = true
		if c.INS == insVerify && len(c.Data) > 0 {
			return apdu.Response{}, fmt.Errorf("%w (%04X). The PIN may have used a try", ErrUnprotected, resp.SW)
		}
		return apdu.Response{}, fmt.Errorf("%w (%04X)", ErrUnprotected, resp.SW)
	}
	plain, err := s.SM.Decode(append(resp.Data, resp.SW1(), resp.SW2()))
	if err != nil {
		s.broken = true
		return apdu.Response{}, fmt.Errorf("checking the card's answer: %w", err)
	}
	return apdu.Response{Data: plain.Data, SW: plain.Status}, nil
}

const swWrongLength = 0x6700

func transmit(t Transmitter, raw []byte) (apdu.Response, error) {
	out, err := t.Transceive(raw)
	if err != nil {
		return apdu.Response{}, fmt.Errorf("talking to the card: %w", err)
	}
	return apdu.ParseResponse(out)
}

// getResponse follows 61xx chains.
func getResponse(t Transmitter, resp apdu.Response) (apdu.Response, error) {
	data := resp.Data
	for i := 0; resp.SW1() == 0x61; i++ {
		if i >= maxChain {
			return apdu.Response{}, errors.New("too many GET RESPONSE rounds")
		}
		le := int(resp.SW2())
		if le == 0 {
			le = 256
		}
		raw, err := apdu.Command{INS: 0xC0, Le: le}.Bytes()
		if err != nil {
			return apdu.Response{}, err
		}
		if resp, err = transmit(t, raw); err != nil {
			return apdu.Response{}, err
		}
		data = append(data, resp.Data...)
	}
	resp.Data = data
	return resp, nil
}

func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
