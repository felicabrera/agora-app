package cedula_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/felicabrera/agora-app/core/cedula"
	"github.com/felicabrera/agora-app/core/internal/challenge"
	"github.com/felicabrera/agora-app/core/internal/simcard"
)

// recorder keeps every command sent to the card.
type recorder struct {
	card     *simcard.Card
	commands [][]byte
}

func (r *recorder) BeginExclusive() error { return r.card.BeginExclusive() }

func (r *recorder) EndExclusive() error { return r.card.EndExclusive() }

func (r *recorder) Transceive(c []byte) ([]byte, error) {
	r.commands = append(r.commands, append([]byte(nil), c...))
	return r.card.Transceive(c)
}

type scenario struct {
	name string
	open func(t *testing.T) (*simcard.Card, *recorder, *cedula.Session)
}

func openContact(t0 bool) func(t *testing.T) (*simcard.Card, *recorder, *cedula.Session) {
	return func(t *testing.T) (*simcard.Card, *recorder, *cedula.Session) {
		t.Helper()
		c, err := simcard.New()
		if err != nil {
			t.Fatal(err)
		}
		c.T0 = t0
		r := &recorder{card: c}
		s, err := cedula.OpenContact(r)
		if err != nil {
			t.Fatal(err)
		}
		return c, r, s
	}
}

func openNFC(shortOnly bool) func(t *testing.T) (*simcard.Card, *recorder, *cedula.Session) {
	return func(t *testing.T) (*simcard.Card, *recorder, *cedula.Session) {
		t.Helper()
		c, err := simcard.NewNFC()
		if err != nil {
			t.Fatal(err)
		}
		c.ShortOnly = shortOnly
		r := &recorder{card: c}
		s, err := cedula.OpenNFC(r, simcard.DocumentNumber, simcard.BirthDate, simcard.ExpiryDate)
		if err != nil {
			t.Fatal(err)
		}
		return c, r, s
	}
}

var scenarios = []scenario{
	{"contact", openContact(false)},
	{"contact with 61xx answers", openContact(true)},
	{"nfc", openNFC(false)},
	{"nfc without extended length", openNFC(true)},
}

func testChallenge(t *testing.T) []byte {
	t.Helper()
	m, err := challenge.NewTest(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil || !strings.HasPrefix(err.Error(), code+": ") {
		t.Fatalf("error %v, want code %q", err, code)
	}
}

func TestSign(t *testing.T) {
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			sim, _, s := sc.open(t)
			der, err := s.Certificate()
			if err != nil || !bytes.Equal(der, sim.Leaf.Raw) {
				t.Fatalf("certificate: %d bytes, %v", len(der), err)
			}
			tries, err := s.PINTriesLeft()
			if err != nil || tries != simcard.MaxTries {
				t.Fatalf("tries: %d, %v", tries, err)
			}
			pin := []byte(simcard.PIN)
			msg := testChallenge(t)
			got, err := s.Sign(pin, msg)
			if err != nil {
				t.Fatal(err)
			}
			cert, err := x509.ParseCertificate(got.Certificate)
			if err != nil {
				t.Fatal(err)
			}
			digest := sha256.Sum256(msg)
			if verr := rsa.VerifyPKCS1v15(cert.PublicKey.(*rsa.PublicKey), crypto.SHA256, digest[:], got.Value); verr != nil {
				t.Fatal(verr)
			}
			if !bytes.Equal(pin, make([]byte, len(pin))) {
				t.Error("the PIN was not wiped")
			}
			if sim.VerifyCount != 1 || sim.UnguardedVerifyCount != 0 {
				t.Errorf("the card received %d PINs, %d without exclusive use", sim.VerifyCount, sim.UnguardedVerifyCount)
			}
			_, err = s.Sign([]byte(simcard.PIN), msg)
			wantCode(t, err, cedula.CodeSessionUsed)
		})
	}
}

// Over NFC the PIN and the commands after PACE never travel in the clear.
func TestNFCKeepsThePINProtected(t *testing.T) {
	_, r, s := openNFC(false)(t)
	if _, err := s.Sign([]byte(simcard.PIN), testChallenge(t)); err != nil {
		t.Fatal(err)
	}
	for _, c := range r.commands {
		if bytes.Contains(c, []byte(simcard.PIN)) {
			t.Fatalf("PIN in the clear: % X", c)
		}
		if c[1] == 0x20 && c[0]&0x0C != 0x0C {
			t.Fatalf("unprotected VERIFY: % X", c)
		}
	}
}

func TestWrongPINIsTriedOnce(t *testing.T) {
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			sim, _, s := sc.open(t)
			_, err := s.Sign([]byte("0000"), testChallenge(t))
			wantCode(t, err, cedula.CodeWrongPIN)
			_, err = s.Sign([]byte(simcard.PIN), testChallenge(t))
			wantCode(t, err, cedula.CodeSessionUsed)
			if sim.VerifyCount != 1 || sim.TriesLeft() != simcard.MaxTries-1 {
				t.Errorf("%d PINs received, %d tries left", sim.VerifyCount, sim.TriesLeft())
			}
		})
	}
}

func TestThePINIsNotSent(t *testing.T) {
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			sim, _, s := sc.open(t)
			_, err := s.Sign([]byte(simcard.PIN), []byte("pay 1000 to somebody"))
			wantCode(t, err, cedula.CodeChallenge)
			_, err = s.Sign([]byte("12"), testChallenge(t))
			wantCode(t, err, cedula.CodePINFormat)
			sim.SetTriesLeft(1)
			_, err = s.Sign([]byte(simcard.PIN), testChallenge(t))
			wantCode(t, err, cedula.CodeFewTries)
			sim.SetTriesLeft(0)
			_, err = s.Sign([]byte(simcard.PIN), testChallenge(t))
			wantCode(t, err, cedula.CodePINBlocked)
			if sim.VerifyCount != 0 {
				t.Fatalf("the card received %d PINs", sim.VerifyCount)
			}
		})
	}
}

// captureLogs sends the default logger, which the PACE library uses, to a
// buffer for the length of the test.
func captureLogs(t *testing.T, level slog.Level) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	// The time is left out so that the digits of a timestamp cannot look like
	// the PIN to logLeaksPIN.
	dropTime := func(_ []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey {
			return slog.Attr{}
		}
		return a
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: level, ReplaceAttr: dropTime})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

// logLeaksPIN reports whether the log holds the PIN as text, with or without the
// zero padding it has in the VERIFY block, or in hexadecimal.
func logLeaksPIN(text string) bool {
	return strings.Contains(text, simcard.PIN) ||
		strings.Contains(strings.ToLower(text), hex.EncodeToString([]byte(simcard.PIN)))
}

func TestPINNeverLogged(t *testing.T) {
	logs := captureLogs(t, slog.LevelInfo)
	_, _, s := openNFC(false)(t)
	if _, err := s.Sign([]byte(simcard.PIN), testChallenge(t)); err != nil {
		t.Fatal(err)
	}
	if text := logs.String(); logLeaksPIN(text) {
		t.Fatalf("PIN in the log: %s", text)
	}
}

func TestPINNotSentWhileDebugLogging(t *testing.T) {
	logs := captureLogs(t, slog.LevelDebug)
	sim, _, s := openNFC(false)(t)
	_, err := s.Sign([]byte(simcard.PIN), testChallenge(t))
	wantCode(t, err, cedula.CodeCard)
	if sim.VerifyCount != 0 {
		t.Fatal("the PIN was sent")
	}
	if logLeaksPIN(logs.String()) {
		t.Fatal("PIN in the log")
	}
	if !slog.Default().Enabled(context.Background(), slog.LevelDebug) {
		t.Fatal("test setup: debug logging is off")
	}
}

func TestOpenNFCWithWrongCardData(t *testing.T) {
	sim, err := simcard.NewNFC()
	if err != nil {
		t.Fatal(err)
	}
	_, err = cedula.OpenNFC(sim, simcard.DocumentNumber, "910101", simcard.ExpiryDate)
	wantCode(t, err, cedula.CodeCard)
	if sim.TriesLeft() != simcard.MaxTries {
		t.Error("wrong card data used a PIN try")
	}
}

// noLock is a transport that cannot keep the card to itself.
type noLock struct{ *simcard.Card }

func (noLock) BeginExclusive() error { return errors.New("another program holds the card") }

func TestPINNotSentWithoutExclusiveUse(t *testing.T) {
	sim, err := simcard.New()
	if err != nil {
		t.Fatal(err)
	}
	s, err := cedula.OpenContact(noLock{sim})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Sign([]byte(simcard.PIN), testChallenge(t))
	wantCode(t, err, cedula.CodeCard)
	if sim.VerifyCount != 0 {
		t.Fatal("the PIN was sent")
	}
}

// Two sessions on one card must not both pass the counter check: with two
// tries left, only one wrong PIN may reach the card.
func TestSessionsCannotSpendTheLastTry(t *testing.T) {
	sim, err := simcard.New()
	if err != nil {
		t.Fatal(err)
	}
	var sessions [2]*cedula.Session
	for i := range sessions {
		if sessions[i], err = cedula.OpenContact(sim); err != nil {
			t.Fatal(err)
		}
	}
	sim.SetTriesLeft(2)
	messages := [2][]byte{testChallenge(t), testChallenge(t)}

	var errs [2]error
	var wg sync.WaitGroup
	for i := range sessions {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = sessions[i].Sign([]byte("0000"), messages[i])
		}()
	}
	wg.Wait()

	if sim.VerifyCount != 1 || sim.TriesLeft() != 1 {
		t.Fatalf("%d PINs received, %d tries left: %v", sim.VerifyCount, sim.TriesLeft(), errs)
	}
}

// A certificate is returned whole or not at all, whatever size the card says.
func TestCertificateReadIsComplete(t *testing.T) {
	for name, open := range map[string]func() (*simcard.Card, error){"contact": simcard.New, "nfc": simcard.NewNFC} {
		t.Run(name, func(t *testing.T) {
			sim, err := open()
			if err != nil {
				t.Fatal(err)
			}
			var s *cedula.Session
			if name == "nfc" {
				s, err = cedula.OpenNFC(sim, simcard.DocumentNumber, simcard.BirthDate, simcard.ExpiryDate)
			} else {
				s, err = cedula.OpenContact(sim)
			}
			if err != nil {
				t.Fatal(err)
			}

			sim.FileLimit = 300
			der, err := s.Certificate()
			wantCode(t, err, cedula.CodeCard)
			if der != nil || !strings.Contains(err.Error(), "incomplete certificate") {
				t.Fatalf("%d bytes, %v", len(der), err)
			}
			_, err = s.Sign([]byte(simcard.PIN), testChallenge(t))
			wantCode(t, err, cedula.CodeCard)
			if sim.VerifyCount != 0 {
				t.Fatal("the PIN was sent")
			}

			sim.FileLimit, sim.FileSizeExtra = 0, 7
			der, err = s.Certificate()
			if err != nil || !bytes.Equal(der, sim.Leaf.Raw) {
				t.Fatalf("overstated size: %d bytes, %v", len(der), err)
			}
		})
	}
}

// meddler answers a protected VERIFY itself, as something between the phone
// and the chip could, with a status that carries no protection.
type meddler struct {
	*simcard.Card
	withPIN bool // answer the VERIFY that carries the PIN, else the query
	status  []byte
}

func (m meddler) Transceive(c []byte) ([]byte, error) {
	// Protected commands keep their data in tag 87, after the header and Lc.
	hasData := len(c) > 5 && c[5] == 0x87
	if len(c) > 3 && c[0]&0x0C == 0x0C && c[1] == 0x20 && hasData == m.withPIN {
		return m.status, nil
	}
	return m.Card.Transceive(c)
}

// Over NFC, nothing is believed about the PIN unless the chip protected it.
func TestUnprotectedAnswersAreRejected(t *testing.T) {
	for name, tc := range map[string]struct {
		withPIN bool
		status  []byte
	}{
		"try counter":           {false, []byte{0x63, 0xC2}},
		"blocked at the query":  {false, []byte{0x69, 0x83}},
		"success at the query":  {false, []byte{0x90, 0x00}},
		"blocked after the PIN": {true, []byte{0x69, 0x83}},
		"wrong after the PIN":   {true, []byte{0x63, 0xC2}},
		"success after the PIN": {true, []byte{0x90, 0x00}},
	} {
		t.Run(name, func(t *testing.T) {
			sim, err := simcard.NewNFC()
			if err != nil {
				t.Fatal(err)
			}
			s, err := cedula.OpenNFC(meddler{sim, tc.withPIN, tc.status}, simcard.DocumentNumber, simcard.BirthDate, simcard.ExpiryDate)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.withPIN {
				n, qerr := s.PINTriesLeft()
				wantCode(t, qerr, cedula.CodeCard)
				if n != 0 {
					t.Errorf("%d tries reported from an unprotected answer", n)
				}
				// The channel is over, so the PIN stays with the phone.
			}
			got, err := s.Sign([]byte(simcard.PIN), testChallenge(t))
			wantCode(t, err, cedula.CodeCard)
			if got != nil || sim.VerifyCount != 0 {
				t.Errorf("signature %v, %d PINs received", got != nil, sim.VerifyCount)
			}
			if tc.withPIN && !strings.Contains(err.Error(), "may have used a try") {
				t.Errorf("the error does not warn about the try: %v", err)
			}
		})
	}
}

// stuck is a transport that cannot give the card back.
type stuck struct{ *simcard.Card }

var errStuck = errors.New("the reader stopped answering")

func (stuck) EndExclusive() error { return errStuck }

func TestReleaseErrorIsReturned(t *testing.T) {
	for name, pin := range map[string]string{"after signing": simcard.PIN, "after a wrong PIN": "0000"} {
		t.Run(name, func(t *testing.T) {
			sim, err := simcard.New()
			if err != nil {
				t.Fatal(err)
			}
			s, err := cedula.OpenContact(stuck{sim})
			if err != nil {
				t.Fatal(err)
			}
			got, err := s.Sign([]byte(pin), testChallenge(t))
			if got != nil || !errors.Is(err, errStuck) {
				t.Fatalf("signature %v, error %v", got != nil, err)
			}
			code := cedula.CodeCard
			if pin != simcard.PIN {
				code = cedula.CodeWrongPIN
			}
			wantCode(t, err, code)
		})
	}
}

type broken struct{}

func (broken) BeginExclusive() error { return nil }

func (broken) EndExclusive() error { return nil }

func (broken) Transceive([]byte) ([]byte, error) { return nil, errors.New("card removed") }

func TestTransportErrors(t *testing.T) {
	_, err := cedula.OpenContact(broken{})
	wantCode(t, err, cedula.CodeCard)
	_, err = cedula.OpenNFC(broken{}, simcard.DocumentNumber, simcard.BirthDate, simcard.ExpiryDate)
	wantCode(t, err, cedula.CodeCard)
	if !strings.Contains(err.Error(), "card removed") {
		t.Errorf("transport error lost: %v", err)
	}
}
