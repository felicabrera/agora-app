package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ebfe/scard"
)

// reader is an open connection to a card in a PC/SC reader. It implements
// cedula.Transport.
type reader struct {
	ctx  *scard.Context
	card *scard.Card
	name string
}

func listReaders() ([]string, error) {
	ctx, err := scard.EstablishContext()
	if err != nil {
		return nil, fmt.Errorf("could not reach the smart card service: %w", err)
	}
	defer func() { _ = ctx.Release() }()
	names, err := ctx.ListReaders()
	if errors.Is(err, scard.ErrNoReadersAvailable) {
		return nil, nil
	}
	return names, err
}

// pickReader returns the only reader, or the first whose name contains match.
func pickReader(names []string, match string) (string, error) {
	switch {
	case len(names) == 0:
		return "", errors.New("no smart card reader found: plug it in and try again")
	case match != "":
		for _, n := range names {
			if strings.Contains(strings.ToLower(n), strings.ToLower(match)) {
				return n, nil
			}
		}
		return "", fmt.Errorf("no reader matches %q (found: %s)", match, strings.Join(names, ", "))
	case len(names) == 1:
		return names[0], nil
	default:
		return "", fmt.Errorf("several readers found, choose one with -reader: %s", strings.Join(names, ", "))
	}
}

// openReader waits for a card and locks it for this program.
func openReader(match string, wait time.Duration) (*reader, error) {
	names, err := listReaders()
	if err != nil {
		return nil, err
	}
	name, err := pickReader(names, match)
	if err != nil {
		return nil, err
	}
	ctx, err := scard.EstablishContext()
	if err != nil {
		return nil, fmt.Errorf("could not reach the smart card service: %w", err)
	}
	r := &reader{ctx: ctx, name: name}
	states := []scard.ReaderState{{Reader: name, CurrentState: scard.StateUnaware}}
	for deadline := time.Now().Add(wait); ; {
		if werr := ctx.GetStatusChange(states, 500*time.Millisecond); werr != nil && !errors.Is(werr, scard.ErrTimeout) {
			r.close()
			return nil, werr
		}
		if states[0].EventState&scard.StatePresent != 0 {
			break
		}
		if time.Now().After(deadline) {
			r.close()
			return nil, fmt.Errorf("no card in %q: insert the card and try again", name)
		}
		states[0].CurrentState = states[0].EventState
	}
	card, err := ctx.Connect(name, scard.ShareShared, scard.ProtocolAny)
	if err != nil {
		r.close()
		return nil, fmt.Errorf("could not connect to the card: %w", err)
	}
	if err := card.BeginTransaction(); err != nil {
		_ = card.Disconnect(scard.LeaveCard)
		r.close()
		return nil, fmt.Errorf("could not lock the card: %w", err)
	}
	r.card = card
	return r, nil
}

// Transceive implements cedula.Transport.
func (r *reader) Transceive(command []byte) ([]byte, error) {
	return r.card.Transmit(command)
}

// BeginExclusive implements cedula.Transport. The PC/SC transaction is taken
// when the reader is opened and kept until it is closed, so there is nothing
// more to take; without it the PIN is not sent.
func (r *reader) BeginExclusive() error {
	if r.card == nil {
		return errors.New("the card is not locked for this program")
	}
	return nil
}

// EndExclusive implements cedula.Transport. The transaction ends in close.
func (r *reader) EndExclusive() error { return nil }

// close resets the card, so that a verified PIN does not outlive the program.
func (r *reader) close() {
	if r.card != nil {
		_ = r.card.EndTransaction(scard.ResetCard)
		_ = r.card.Disconnect(scard.ResetCard)
	}
	_ = r.ctx.Release()
}
