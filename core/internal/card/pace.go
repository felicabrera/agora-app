package card

import (
	"errors"
	"fmt"

	"github.com/gmrtd/gmrtd/document"
	"github.com/gmrtd/gmrtd/iso7816"
	"github.com/gmrtd/gmrtd/pace"
	"github.com/gmrtd/gmrtd/password"
)

// fileCardAccess is EF.CardAccess, where the chip advertises PACE.
const fileCardAccess = 0x011C

// OpenPACE runs PACE with the key derived from the data of the machine
// readable zone and returns the protected channel. The MRZ data is not the
// PIN: a mistake here does not use a PIN try.
func OpenPACE(t Transmitter, documentNumber, birthDate, expiryDate string) (*Secure, error) {
	pass, err := password.NewPasswordMrzi(documentNumber, birthDate, expiryDate)
	if err != nil {
		return nil, fmt.Errorf("card number or dates not valid: %w", err)
	}

	ad := &transceiver{t: t}
	nfc := iso7816.NewNfcSession(ad)
	// Selecting the master file is not needed after a fresh connection and
	// some chips refuse every form of it, so a failure here is not fatal.
	_ = nfc.SelectMF()

	raw, err := nfc.ReadFile(fileCardAccess)
	if err != nil || len(raw) == 0 {
		return nil, ad.wrap("this card does not offer NFC reading with PACE", err)
	}
	access, err := document.NewCardAccess(raw)
	if err != nil {
		return nil, fmt.Errorf("could not read the card's PACE settings: %w", err)
	}
	doc := &document.Document{}
	doc.Mf.CardAccess = access

	result, _, err := pace.NewPace(nfc, doc, pass).DoPACE()
	if err != nil {
		return nil, ad.wrap("could not open the secure channel (check the card number and dates)", err)
	}
	sm, ok := nfc.SM().(*iso7816.SecureMessaging)
	if result == nil || !result.Success || !ok {
		return nil, errors.New("could not open the secure channel")
	}
	return &Secure{T: t, SM: sm}, nil
}

// transceiver adapts a Transmitter to the PACE library, which has no error
// result, keeping the last transport error.
type transceiver struct {
	t   Transmitter
	err error
}

// Transceive implements iso7816.Transceiver.
func (a *transceiver) Transceive(_, _, _, _ int, _ []byte, _ int, encoded []byte) []byte {
	out, err := a.t.Transceive(encoded)
	if err != nil {
		a.err = err
		return nil
	}
	return out
}

func (a *transceiver) wrap(msg string, err error) error {
	switch {
	case a.err != nil:
		return fmt.Errorf("talking to the card: %w", a.err)
	case err != nil:
		return fmt.Errorf("%s: %w", msg, err)
	default:
		return errors.New(msg)
	}
}
