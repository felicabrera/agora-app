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
			if sim.VerifyCount != 1 {
				t.Errorf("the card received %d PINs", sim.VerifyCount)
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
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: level})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestPINNeverLogged(t *testing.T) {
	logs := captureLogs(t, slog.LevelInfo)
	_, _, s := openNFC(false)(t)
	if _, err := s.Sign([]byte(simcard.PIN), testChallenge(t)); err != nil {
		t.Fatal(err)
	}
	text := logs.String()
	for _, leak := range []string{simcard.PIN + "\x00", hex.EncodeToString([]byte(simcard.PIN))} {
		if strings.Contains(strings.ToLower(text), leak) {
			t.Fatalf("PIN in the log: %s", text)
		}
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
	if strings.Contains(logs.String(), hex.EncodeToString([]byte(simcard.PIN))) {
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

type broken struct{}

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
