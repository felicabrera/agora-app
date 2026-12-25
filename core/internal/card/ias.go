package card

import (
	"bytes"
	"encoding/asn1"
	"errors"
	"fmt"

	"github.com/felicabrera/agora-app/core/internal/apdu"
)

// The commands follow Agesic's public guide "Guía de uso de Cédula de
// Identidad con chip a través de APDU" and are the ones proven with a USB
// reader in felicabrera/cedula-uy-auth-poc.

// AID of the IAS application on the Uruguayan identity card.
var AID = []byte{0xA0, 0x00, 0x00, 0x00, 0x18, 0x40, 0x00, 0x00, 0x01, 0x63, 0x42, 0x00}

// fileCertificate is the holder certificate (X.509, DER).
var fileCertificate = []byte{0xB0, 0x01}

const (
	// pinRef is the global PIN reference used by VERIFY.
	pinRef = 0x11
	// pinBlockLen is the fixed length of the VERIFY data field.
	pinBlockLen = 12
	// MinPINLen is the shortest PIN that is sent to the card.
	MinPINLen = 4
	// keyRef is the private key used to sign.
	keyRef = 0x01
	// algRSASHA256 selects RSA with SHA-256 and PKCS#1 v1.5 padding.
	algRSASHA256 = 0x42
	// chunkPlain and chunkSecure are the READ BINARY sizes: under secure
	// messaging the answer also carries padding and a MAC within 256 bytes.
	chunkPlain  = 0xFF
	chunkSecure = 0xDF
	// maxFile bounds the certificate file.
	maxFile = 0x7FFF
)

// MinTriesToAttempt is the smallest try counter at which a PIN is presented.
// With one try left a wrong PIN blocks the card.
const MinTriesToAttempt = 2

// ErrPINBlocked means the card reports the PIN as blocked.
var ErrPINBlocked = errors.New("the card reports the PIN as blocked; only DNIC can unblock it")

// ErrTriesUnknown means the card did not report its try counter.
var ErrTriesUnknown = errors.New("the card did not report how many PIN tries are left")

// ErrAlreadyVerified means the PIN is already verified on this connection.
var ErrAlreadyVerified = errors.New("the PIN is already verified on this connection: remove the card and start again")

// WrongPINError is returned after a failed VERIFY.
type WrongPINError struct{ TriesLeft int }

func (e *WrongPINError) Error() string {
	return fmt.Sprintf("wrong PIN, %d tries left", e.TriesLeft)
}

// IAS runs the identification application's commands over a channel.
type IAS struct {
	Ch Channel
	// Secured selects the smaller read size that fits secure messaging.
	Secured bool
}

// Select selects the IAS application. It must run before anything else.
func (c IAS) Select() error {
	r, err := c.Ch.Send(apdu.Command{INS: 0xA4, P1: 0x04, Data: AID, Le: 0})
	if err != nil {
		return err
	}
	if !r.OK() {
		return &apdu.StatusError{Op: "select the identification application", SW: r.SW}
	}
	return nil
}

// Certificate reads the holder certificate (DER).
func (c IAS) Certificate() ([]byte, error) {
	r, err := c.Ch.Send(apdu.Command{INS: 0xA4, Data: fileCertificate, Le: 0})
	if err != nil {
		return nil, err
	}
	if !r.OK() {
		return nil, &apdu.StatusError{Op: "select the certificate file", SW: r.SW}
	}
	size, err := fileSize(r.Data)
	if err != nil {
		return nil, err
	}
	if size > maxFile {
		return nil, fmt.Errorf("certificate file too large (%d bytes)", size)
	}
	chunk := chunkPlain
	if c.Secured {
		chunk = chunkSecure
	}
	out := make([]byte, 0, size)
	for off := 0; off < size; {
		n := min(size-off, chunk)
		r, err := c.Ch.Send(apdu.Command{INS: 0xB0, P1: byte(off >> 8), P2: byte(off & 0xFF), Le: n}) // #nosec G115 -- off is at most maxFile
		if err != nil {
			return nil, err
		}
		const endOfFile = 0x6282
		if !r.OK() && r.SW != endOfFile {
			return nil, &apdu.StatusError{Op: "read the certificate file", SW: r.SW}
		}
		if len(r.Data) == 0 {
			break
		}
		out = append(out, r.Data...)
		off += len(r.Data)
		// Stop as soon as the certificate is whole: a card that reports a
		// size larger than the real one would answer the next read with an
		// error, and that must not discard a certificate that arrived complete.
		if wholeDER(out) || r.SW == endOfFile {
			break
		}
	}
	// A certificate cut short is never returned. Completeness is judged by
	// the length the certificate declares for itself, because the file size
	// a card reports may also count the file's structure.
	if !wholeDER(out) {
		return nil, fmt.Errorf("incomplete certificate: read %d of %d bytes", len(out), size)
	}
	return out, nil
}

// wholeDER reports whether b is exactly one DER sequence, neither cut short nor
// followed by anything else.
func wholeDER(b []byte) bool {
	var v asn1.RawValue
	rest, err := asn1.Unmarshal(b, &v)
	return err == nil && len(rest) == 0 && v.Class == asn1.ClassUniversal && v.Tag == asn1.TagSequence && v.IsCompound
}

// fileSize finds the file size in an FCP or FCI template: tag 80 or 81 inside
// 62 or 6F, falling back to bytes 4 and 5, where Agesic's guide puts it.
func fileSize(fci []byte) (int, error) {
	body := fci
	if len(fci) >= 2 && (fci[0] == 0x62 || fci[0] == 0x6F) {
		if l := int(fci[1]); 2+l <= len(fci) {
			body = fci[2 : 2+l]
		}
	}
	for i := 0; i+1 < len(body); {
		tag, l := body[i], int(body[i+1])
		if i+2+l > len(body) {
			break
		}
		if (tag == 0x80 || tag == 0x81) && l >= 1 && l <= 3 {
			v := 0
			for _, b := range body[i+2 : i+2+l] {
				v = v<<8 | int(b)
			}
			if v > 0 {
				return v, nil
			}
		}
		i += 2 + l
	}
	if len(fci) >= 6 {
		if v := int(fci[4])<<8 | int(fci[5]); v > 0 {
			return v, nil
		}
	}
	return 0, errors.New("the card did not say how large the certificate file is")
}

// PINTriesLeft asks how many PIN tries are left without presenting a PIN.
func (c IAS) PINTriesLeft() (int, error) {
	r, err := c.Ch.Send(apdu.Command{INS: insVerify, P2: pinRef, Le: apdu.NoLe})
	if err != nil {
		return 0, err
	}
	switch {
	case r.OK():
		return 0, ErrAlreadyVerified
	case r.SW&0xFFF0 == 0x63C0:
		return int(r.SW & 0x0F), nil
	case r.SW == 0x6983:
		return 0, ErrPINBlocked
	default:
		return 0, fmt.Errorf("%w (%04X)", ErrTriesUnknown, r.SW)
	}
}

// ValidPIN reports whether pin can be sent to the card at all.
func ValidPIN(pin []byte) bool {
	if len(pin) < MinPINLen || len(pin) > pinBlockLen {
		return false
	}
	for _, b := range pin {
		if b < 0x20 || b > 0x7E {
			return false
		}
	}
	return true
}

// VerifyPIN presents the PIN once. It never retries.
func (c IAS) VerifyPIN(pin []byte) error {
	if !ValidPIN(pin) {
		return errors.New("the PIN must have between 4 and 12 plain characters")
	}
	block := make([]byte, pinBlockLen)
	defer wipe(block)
	copy(block, pin)

	r, err := c.Ch.Send(apdu.Command{INS: insVerify, P2: pinRef, Data: block, Le: apdu.NoLe})
	if err != nil {
		return err
	}
	switch {
	case r.OK():
		return nil
	case r.SW&0xFFF0 == 0x63C0:
		return &WrongPINError{TriesLeft: int(r.SW & 0x0F)}
	case r.SW == 0x6983:
		return ErrPINBlocked
	default:
		return &apdu.StatusError{Op: "verify the PIN", SW: r.SW}
	}
}

// SignSHA256 asks the card to sign a SHA-256 digest (MSE SET, PSO HASH and
// PSO COMPUTE DIGITAL SIGNATURE). The PIN must be verified first.
func (c IAS) SignSHA256(digest []byte) ([]byte, error) {
	if len(digest) != 32 {
		return nil, errors.New("the digest must be 32 bytes")
	}
	mse := []byte{0x84, 0x01, keyRef, 0x80, 0x01, algRSASHA256}
	r, err := c.Ch.Send(apdu.Command{INS: 0x22, P1: 0x41, P2: 0xB6, Data: mse, Le: apdu.NoLe})
	if err != nil {
		return nil, err
	}
	if !r.OK() {
		return nil, &apdu.StatusError{Op: "choose the signing key", SW: r.SW}
	}
	hash := append([]byte{0x90, 32}, digest...)
	r, err = c.Ch.Send(apdu.Command{INS: 0x2A, P1: 0x90, P2: 0xA0, Data: hash, Le: apdu.NoLe})
	if err != nil {
		return nil, err
	}
	if !r.OK() {
		return nil, &apdu.StatusError{Op: "send the hash", SW: r.SW}
	}

	// A 2048-bit signature plus secure messaging does not fit a short
	// response, so over NFC an extended one is asked for first.
	sign := apdu.Command{INS: 0x2A, P1: 0x9E, P2: 0x9A, Le: 256}
	if c.Secured {
		sign.Le = 65536
	}
	r, err = c.Ch.Send(sign)
	if err != nil {
		return nil, err
	}
	if c.Secured && r.SW == swWrongLength {
		sign.Le = 256
		if r, err = c.Ch.Send(sign); err != nil {
			return nil, err
		}
	}
	if !r.OK() {
		return nil, &apdu.StatusError{Op: "sign", SW: r.SW}
	}
	if len(r.Data) == 0 {
		return nil, errors.New("the card returned an empty signature")
	}
	return bytes.Clone(r.Data), nil
}
