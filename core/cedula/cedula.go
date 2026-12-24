// Package cedula reads the Uruguayan identity card (cédula) and has it sign an
// ÁGORA authentication challenge after the holder types the PIN. It is the
// core shared by the iOS and Android apps, which gomobile binds it into, and
// by the desktop test tool.
//
// The caller gives it a Transport that reaches the card: Core NFC on iOS,
// IsoDep on Android or a smart card reader on a computer. The Transport must
// be able to keep the card to itself, so that no other connection can use a
// PIN try between the check of the counter and the PIN.
//
// The PIN goes to the chip and nowhere else. The package does not log or
// store it, presents it at most once per session, never with fewer than two
// tries left, and never retries.
//
// Every error message starts with one of the Code constants followed by ": ",
// so that the apps can tell the cases apart.
package cedula

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"errors"
	"fmt"
	"sync"

	"github.com/felicabrera/agora-app/core/internal/card"
	"github.com/felicabrera/agora-app/core/internal/challenge"
)

// Codes that start every error message.
const (
	CodeCard        = "card"          // the card or the connection failed
	CodeChallenge   = "bad_challenge" // the text to sign is not an ÁGORA challenge
	CodePINFormat   = "bad_pin"       // the PIN was not sent: wrong length or characters
	CodeWrongPIN    = "wrong_pin"     // the card refused the PIN; one try was used
	CodePINBlocked  = "pin_blocked"   // only DNIC can unblock it
	CodeFewTries    = "few_tries"     // fewer than two tries left, so it was not sent
	CodeSessionUsed = "session_used"  // open a new session
)

// signing serialises Sign across every session of the process, so that two
// sessions on one card cannot both pass the try counter check before either
// presents its PIN.
var signing sync.Mutex

// Transport reaches the card.
type Transport interface {
	// BeginExclusive takes exclusive use of the card until EndExclusive: no
	// other connection or program may send it a command in between. It must
	// fail if it cannot guarantee that, and then no PIN is sent. With PC/SC
	// it is SCardBeginTransaction. On a phone the connected NFC tag session
	// already owns the card, so it checks that the connection is still open,
	// and the app keeps a single connection to the tag.
	BeginExclusive() error
	// EndExclusive gives the exclusive use back. Sign returns its error, so
	// that the app knows the connection was not handed back cleanly.
	EndExclusive() error
	// Transceive sends one command APDU and returns the response data
	// followed by the two status bytes.
	Transceive(command []byte) ([]byte, error)
}

// Session is an open conversation with one card. It is not safe for
// concurrent use.
type Session struct {
	transport Transport
	ias       card.IAS
	used      bool
}

// Signature is what a verifier needs to authenticate the holder.
type Signature struct {
	// Certificate is the holder certificate (X.509, DER).
	Certificate []byte
	// Value is the RSA PKCS#1 v1.5 signature of the SHA-256 of the challenge.
	Value []byte
}

// OpenNFC opens the card over NFC. The document number, date of birth and
// date of expiry (YYMMDD) come from the machine readable zone on the back of
// the card; they are needed to open the PACE channel. Only cards issued with
// a contactless chip (since 2022) can be read this way.
func OpenNFC(t Transport, documentNumber, birthDate, expiryDate string) (*Session, error) {
	ch, err := card.OpenPACE(t, documentNumber, birthDate, expiryDate)
	if err != nil {
		return nil, coded(CodeCard, err)
	}
	return open(t, card.IAS{Ch: ch, Secured: true})
}

// OpenContact opens the card in a contact reader, where no PACE channel is
// used.
func OpenContact(t Transport) (*Session, error) {
	return open(t, card.IAS{Ch: card.Plain{T: t}})
}

func open(t Transport, ias card.IAS) (*Session, error) {
	if err := ias.Select(); err != nil {
		return nil, coded(CodeCard, err)
	}
	return &Session{transport: t, ias: ias}, nil
}

// Certificate reads the holder certificate (DER). No PIN is needed.
func (s *Session) Certificate() ([]byte, error) {
	der, err := s.ias.Certificate()
	if err != nil {
		return nil, coded(CodeCard, err)
	}
	return der, nil
}

// PINTriesLeft asks the card how many PIN tries are left. No PIN is sent.
func (s *Session) PINTriesLeft() (int, error) {
	n, err := s.ias.PINTriesLeft()
	if err != nil {
		return 0, classify(err)
	}
	return n, nil
}

// Sign presents the PIN and has the card sign the challenge.
//
// Everything that can fail without the PIN is checked first: the challenge's
// format, the certificate and the try counter. The PIN is then presented
// once. A session signs at most once, whatever the outcome. The card is held
// exclusively from before the counter is read until the signature is made. If
// it cannot be released afterwards, Sign returns that error and no signature:
// close the connection and start a new session.
//
// Sign overwrites pin with zeros before returning. Through gomobile that only
// reaches the caller's buffer when it can be written to (NSMutableData on
// iOS); the caller must also clear any copy it holds.
func (s *Session) Sign(pin []byte, message []byte) (signature *Signature, retErr error) {
	defer clear(pin)
	if s.used {
		return nil, coded(CodeSessionUsed, errors.New("this session already presented a PIN"))
	}
	// Copy so that the caller cannot change the text between check and use.
	msg := append([]byte(nil), message...)
	if err := challenge.Check(msg); err != nil {
		return nil, coded(CodeChallenge, err)
	}
	if !card.ValidPIN(pin) {
		return nil, coded(CodePINFormat, errors.New("the PIN must have between 4 and 12 plain characters"))
	}

	signing.Lock()
	defer signing.Unlock()
	if berr := s.transport.BeginExclusive(); berr != nil {
		return nil, coded(CodeCard, fmt.Errorf("could not take exclusive use of the card, so the PIN was not sent: %w", berr))
	}
	defer func() {
		rerr := s.transport.EndExclusive()
		switch {
		case rerr == nil:
		case retErr == nil:
			signature, retErr = nil, coded(CodeCard, fmt.Errorf("the challenge was signed, but the card could not be released: %w", rerr))
		default:
			// The first error keeps its code at the start of the message.
			retErr = fmt.Errorf("%w; the card could not be released either: %w", retErr, rerr)
		}
	}()

	// Selected again under the lock: between Open and here something else may
	// have used the card, and the counter and the PIN must go to this
	// application.
	if serr := s.ias.Select(); serr != nil {
		return nil, coded(CodeCard, serr)
	}
	der, err := s.ias.Certificate()
	if err != nil {
		return nil, coded(CodeCard, err)
	}
	certs, err := x509.ParseCertificates(der)
	if err != nil || len(certs) == 0 {
		return nil, coded(CodeCard, fmt.Errorf("the card's certificate could not be read: %w", err))
	}
	key, ok := certs[0].PublicKey.(*rsa.PublicKey)
	if !ok {
		return nil, coded(CodeCard, errors.New("the card's certificate does not hold an RSA key"))
	}

	tries, err := s.ias.PINTriesLeft()
	if err != nil {
		return nil, classify(err)
	}
	if tries < card.MinTriesToAttempt {
		return nil, coded(CodeFewTries, fmt.Errorf("%d tries left: the PIN was not sent, because a wrong one would block the card", tries))
	}

	s.used = true
	if verr := s.ias.VerifyPIN(pin); verr != nil {
		return nil, classify(verr)
	}
	digest := sha256.Sum256(msg)
	sig, err := s.ias.SignSHA256(digest[:])
	if err != nil {
		return nil, coded(CodeCard, err)
	}
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig); err != nil {
		return nil, coded(CodeCard, errors.New("the card's signature does not match its certificate"))
	}
	return &Signature{Certificate: der, Value: sig}, nil
}

func classify(err error) error {
	var wrong *card.WrongPINError
	switch {
	case errors.As(err, &wrong):
		return coded(CodeWrongPIN, err)
	case errors.Is(err, card.ErrPINBlocked):
		return coded(CodePINBlocked, err)
	default:
		return coded(CodeCard, err)
	}
}

func coded(code string, err error) error {
	return fmt.Errorf("%s: %w", code, err)
}
