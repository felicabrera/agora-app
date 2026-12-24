// Command cedula-test runs the core against a card in a PC/SC reader, to try
// it on a computer before the phone apps exist.
//
// With a contact reader it exercises the certificate, try counter, PIN and
// signature commands. PACE only exists on the contactless chip, so -nfc needs
// a contactless reader; -simulate runs either path without a card.
package main

import (
	"bufio"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/felicabrera/agora-app/core/cedula"
	"github.com/felicabrera/agora-app/core/internal/challenge"
	"github.com/felicabrera/agora-app/core/internal/simcard"
)

const usage = `cedula-test: try the ÁGORA cédula core on a computer

Usage:
  cedula-test readers            list smart card readers
  cedula-test info [flags]       read the card (no PIN is sent)
  cedula-test sign [flags]       type the PIN and sign a test challenge

Flags:
  -reader NAME   use the reader whose name contains NAME
  -nfc           open the card over NFC with PACE (contactless reader)
  -simulate      use a simulated card, no reader needed
  -show-id       show the holder's name and document number
`

type options struct {
	reader   string
	nfc      bool
	simulate bool
	showID   bool
}

func main() {
	if err := run(os.Args[1:], bufio.NewReader(os.Stdin), os.Stdout, hiddenInput()); err != nil {
		if errors.Is(err, errUsage) {
			fmt.Fprint(os.Stderr, usage)
			os.Exit(2)
		}
		fmt.Fprintln(os.Stderr, "RESULT: FAIL.", err)
		os.Exit(1)
	}
}

var errUsage = errors.New("usage")

// secretReader reads one line from the terminal without showing it.
type secretReader func() ([]byte, error)

// hiddenInput returns a secretReader, or nil when the input is not a terminal.
func hiddenInput() secretReader {
	fd := int(os.Stdin.Fd()) // #nosec G115 -- a file descriptor fits an int
	if !term.IsTerminal(fd) {
		return nil
	}
	return func() ([]byte, error) { return term.ReadPassword(fd) }
}

func run(args []string, in *bufio.Reader, out io.Writer, hidden secretReader) error {
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "readers":
		names, err := listReaders()
		if err != nil {
			return err
		}
		if len(names) == 0 {
			say(out, "No smart card readers found.")
		}
		for _, n := range names {
			say(out, n)
		}
		return nil
	case "info", "sign":
		var o options
		fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fs.StringVar(&o.reader, "reader", "", "")
		fs.BoolVar(&o.nfc, "nfc", false, "")
		fs.BoolVar(&o.simulate, "simulate", false, "")
		fs.BoolVar(&o.showID, "show-id", false, "")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 0 {
			return errUsage
		}
		return read(args[0] == "sign", o, in, out, hidden)
	default:
		return errUsage
	}
}

func read(sign bool, o options, in *bufio.Reader, out io.Writer, hidden secretReader) error {
	session, closeCard, err := open(o, in, out)
	if err != nil {
		return err
	}
	defer closeCard()

	der, err := session.Certificate()
	if err != nil {
		return err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return fmt.Errorf("the certificate could not be parsed: %w", err)
	}
	printCertificate(out, cert, o.showID)

	tries, err := session.PINTriesLeft()
	if err != nil {
		return err
	}
	sayf(out, "PIN tries left: %d\n", tries)
	if !sign {
		say(out, "RESULT: PASS. The card was read and no PIN was sent.")
		return nil
	}
	if tries < 2 {
		return errors.New("fewer than two tries left: not asking for the PIN, because a wrong one would block the card")
	}

	message, err := challenge.NewTest(time.Now())
	if err != nil {
		return err
	}
	say(out, "A wrong PIN uses one try, and with no tries left only DNIC can unblock the card.")
	pin, err := readPIN(in, out, o.simulate, hidden)
	if err != nil {
		return err
	}
	if len(pin) == 0 {
		return errors.New("cancelled: nothing was sent to the card")
	}
	if _, err := session.Sign(pin, message); err != nil { // Sign wipes pin
		return err
	}
	say(out, "RESULT: PASS. The card accepted the PIN and its signature matches its certificate.")
	return nil
}

func open(o options, in *bufio.Reader, out io.Writer) (*cedula.Session, func(), error) {
	var transport cedula.Transport
	closeCard := func() {}
	doc, birth, expiry := simcard.DocumentNumber, simcard.BirthDate, simcard.ExpiryDate
	if o.simulate {
		newCard := simcard.New
		if o.nfc {
			newCard = simcard.NewNFC
		}
		card, err := newCard()
		if err != nil {
			return nil, nil, err
		}
		sayf(out, "SIMULATED CARD: this proves nothing about a real one. Its PIN is %s.\n", simcard.PIN)
		transport = card
	} else {
		if o.nfc {
			var err error
			say(out, "From the back of the card (needed to open NFC, this is not the PIN):")
			if doc, err = prompt(in, out, "  Card number: "); err != nil {
				return nil, nil, err
			}
			if birth, err = prompt(in, out, "  Date of birth (YYMMDD): "); err != nil {
				return nil, nil, err
			}
			if expiry, err = prompt(in, out, "  Expiry date (YYMMDD): "); err != nil {
				return nil, nil, err
			}
			doc = strings.ToUpper(doc)
		}
		r, err := openReader(o.reader, 20*time.Second)
		if err != nil {
			return nil, nil, err
		}
		say(out, "Reader:", r.name)
		transport, closeCard = r, r.close
	}

	var session *cedula.Session
	var err error
	if o.nfc {
		session, err = cedula.OpenNFC(transport, doc, birth, expiry)
	} else {
		session, err = cedula.OpenContact(transport)
	}
	if err != nil {
		closeCard()
		return nil, nil, err
	}
	return session, closeCard, nil
}

func prompt(in *bufio.Reader, out io.Writer, label string) (string, error) {
	sayf(out, "%s", label)
	line, err := in.ReadString('\n')
	if err != nil && (!errors.Is(err, io.EOF) || line == "") {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// readPIN reads the PIN without showing it. A real card's PIN is only read
// from a terminal, so that it cannot come from a command line, a pipe or a
// file; the simulated card's may also come from in, for tests.
func readPIN(in *bufio.Reader, out io.Writer, simulated bool, hidden secretReader) ([]byte, error) {
	sayf(out, "%s", "PIN (not shown): ")
	defer say(out, "")
	if hidden != nil && in.Buffered() == 0 {
		return hidden()
	}
	if !simulated {
		return nil, errors.New("the PIN of a real card is only read from a terminal: nothing was sent to the card")
	}
	line, err := prompt(in, io.Discard, "")
	return []byte(line), err
}

func printCertificate(out io.Writer, c *x509.Certificate, showID bool) {
	name, number := c.Subject.CommonName, c.Subject.SerialNumber
	if !showID {
		name, number = mask(name), mask(number)
	}
	sayf(out, "Holder: %s (%s)\nIssuer: %s\nValid until: %s\n",
		name, number, c.Issuer.CommonName, c.NotAfter.Format(time.DateOnly))
}

// say and sayf write to the terminal, where a failed write has nothing useful
// to report.
func say(w io.Writer, a ...any) { _, _ = fmt.Fprintln(w, a...) }

func sayf(w io.Writer, format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) }

// mask keeps the first and last characters, so that output can be shared.
func mask(s string) string {
	r := []rune(s)
	if len(r) <= 4 {
		return strings.Repeat("*", len(r))
	}
	return string(r[:2]) + strings.Repeat("*", len(r)-4) + string(r[len(r)-2:])
}
