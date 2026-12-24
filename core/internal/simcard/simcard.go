// Package simcard is a software stand-in for the identity card. It answers the
// same commands as the real one with a freshly generated key and a throwaway
// certificate chain, over the contact interface or, with NewNFC, behind a PACE
// channel. It lets the whole flow run in tests and demos without a card, a
// reader or any real data. Nothing in it is derived from a real card.
package simcard

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"time"
)

// PIN of the simulated card: a test value.
const PIN = "1357"

// MaxTries is the PIN try counter of the simulated card.
const MaxTries = 3

var aid = []byte{0xA0, 0x00, 0x00, 0x00, 0x18, 0x40, 0x00, 0x00, 0x01, 0x63, 0x42, 0x00}

// Card is a simulated identity card.
type Card struct {
	Root, Leaf *x509.Certificate
	key        *rsa.PrivateKey

	nfc *nfc // nil on the contact interface

	triesLeft int
	verified  bool
	selected  bool
	curFile   []byte
	envSet    bool
	digest    []byte
	pending   []byte // waiting for GET RESPONSE

	// T0 makes long answers come back as 61xx.
	T0 bool
	// ShortOnly makes the NFC card refuse extended length commands.
	ShortOnly bool
	// VerifyCount counts the PINs received, for tests.
	VerifyCount int
	// UnguardedVerifyCount counts the PINs received while the card was not
	// held exclusively, for tests.
	UnguardedVerifyCount int
	// FileLimit, when set, ends the certificate file after that many bytes.
	FileLimit int
	// FileSizeExtra is added to the certificate file size the card reports.
	FileSizeExtra int

	exclusive bool
}

// BeginExclusive implements the exclusive use that a reader or phone gives.
func (c *Card) BeginExclusive() error {
	c.exclusive = true
	return nil
}

// EndExclusive gives the exclusive use back.
func (c *Card) EndExclusive() error {
	c.exclusive = false
	return nil
}

// New builds a simulated card in a contact reader.
func New() (*Card, error) {
	now := time.Now()
	rootKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	rootTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "SIMULATED Root CA (not real)", Country: []string{"UY"}},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	rootDER, err := x509.CreateCertificate(rand.Reader, rootTmpl, rootTmpl, &rootKey.PublicKey, rootKey)
	if err != nil {
		return nil, err
	}
	root, err := x509.ParseCertificate(rootDER)
	if err != nil {
		return nil, err
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	leafTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "SIMULATED HOLDER", SerialNumber: "DNI00000000", Country: []string{"UY"}},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, root, &key.PublicKey, rootKey)
	if err != nil {
		return nil, err
	}
	leaf, err := x509.ParseCertificate(leafDER)
	if err != nil {
		return nil, err
	}
	return &Card{Root: root, Leaf: leaf, key: key, triesLeft: MaxTries}, nil
}

// SetTriesLeft changes the PIN try counter.
func (c *Card) SetTriesLeft(n int) { c.triesLeft = n }

// TriesLeft returns the PIN try counter.
func (c *Card) TriesLeft() int { return c.triesLeft }

// Transceive answers one command APDU.
func (c *Card) Transceive(cmd []byte) ([]byte, error) {
	if c.nfc != nil {
		return c.nfc.transceive(c, cmd)
	}
	p, ok := parse(cmd)
	if !ok {
		return sw(nil, 0x6700), nil
	}
	if p.ins == 0xC0 {
		return c.getResponse(p), nil
	}
	data, status, err := c.ias(p)
	if err != nil {
		return nil, err
	}
	if c.T0 && len(data) > 0 && status == 0x9000 {
		c.pending = data
		return sw(nil, 0x6100|uint16(min(len(data), 256)&0xFF)), nil
	}
	return sw(data, status), nil
}

func (c *Card) getResponse(p command) []byte {
	if c.pending == nil {
		return sw(nil, 0x6985)
	}
	le := p.le
	if le <= 0 {
		le = 256
	}
	n := min(le, len(c.pending))
	out := c.pending[:n]
	c.pending = c.pending[n:]
	if len(c.pending) == 0 {
		c.pending = nil
		return sw(out, 0x9000)
	}
	return sw(out, 0x6100|uint16(min(len(c.pending), 256)&0xFF))
}

// command is a parsed command APDU.
type command struct {
	cla, ins, p1, p2 byte
	data             []byte
	le               int // -1 when absent
}

// parse reads a short or extended command APDU.
func parse(b []byte) (command, bool) {
	if len(b) < 4 {
		return command{}, false
	}
	p := command{cla: b[0], ins: b[1], p1: b[2], p2: b[3], le: -1}
	body := b[4:]
	switch {
	case len(body) == 0:
	case len(body) == 1:
		p.le = int(body[0])
		if p.le == 0 {
			p.le = 256
		}
	case body[0] != 0: // short, with data
		lc := int(body[0])
		if len(body) < 1+lc || len(body) > 2+lc {
			return p, false
		}
		p.data = body[1 : 1+lc]
		if len(body) == 2+lc {
			p.le = int(body[1+lc])
			if p.le == 0 {
				p.le = 256
			}
		}
	case len(body) == 3: // extended, Le only
		p.le = int(body[1])<<8 | int(body[2])
		if p.le == 0 {
			p.le = 65536
		}
	case len(body) > 3: // extended, with data
		lc := int(body[1])<<8 | int(body[2])
		if lc == 0 || len(body) < 3+lc {
			return p, false
		}
		p.data = body[3 : 3+lc]
		if len(body) == 5+lc {
			p.le = int(body[3+lc])<<8 | int(body[4+lc])
			if p.le == 0 {
				p.le = 65536
			}
		}
	default:
		return p, false
	}
	return p, true
}

func sw(data []byte, status uint16) []byte {
	return append(append([]byte(nil), data...), byte(status>>8), byte(status&0xFF)) // #nosec G115 -- two halves of a status word
}

// ias runs one command of the identification application.
func (c *Card) ias(p command) ([]byte, uint16, error) {
	switch p.ins {
	case 0xA4:
		if p.p1 == 0x04 {
			if !bytes.Equal(p.data, aid) {
				return nil, 0x6A82, nil
			}
			c.selected, c.verified, c.envSet, c.digest = true, false, false, nil
			return []byte{0x6F, 0x00}, 0x9000, nil
		}
		if !c.selected || !bytes.Equal(p.data, []byte{0xB0, 0x01}) {
			return nil, 0x6A82, nil
		}
		c.curFile = c.Leaf.Raw
		n := len(c.curFile) + c.FileSizeExtra
		if c.FileLimit > 0 && c.FileLimit < len(c.curFile) {
			c.curFile = c.curFile[:c.FileLimit]
		}
		return []byte{0x62, 0x04, 0x80, 0x02, byte(n >> 8), byte(n & 0xFF)}, 0x9000, nil // #nosec G115 -- the certificate is a few KB

	case 0xB0:
		if c.curFile == nil {
			return nil, 0x6986, nil
		}
		off := int(p.p1)<<8 | int(p.p2)
		le := p.le
		if le <= 0 {
			le = 256
		}
		if off >= len(c.curFile) {
			return nil, 0x6B00, nil
		}
		if off+le > len(c.curFile) {
			return c.curFile[off:], 0x6282, nil
		}
		return c.curFile[off : off+le], 0x9000, nil

	case 0x20:
		if !c.selected || p.p2 != 0x11 {
			return nil, 0x6A86, nil
		}
		if c.triesLeft == 0 {
			return nil, 0x6983, nil
		}
		if p.data == nil {
			if c.verified {
				return nil, 0x9000, nil
			}
			return nil, 0x63C0 | uint16(c.triesLeft&0x0F), nil
		}
		if len(p.data) != 12 {
			return nil, 0x6700, nil
		}
		c.VerifyCount++
		if !c.exclusive {
			c.UnguardedVerifyCount++
		}
		if string(bytes.TrimRight(p.data, "\x00")) == PIN {
			c.triesLeft, c.verified = MaxTries, true
			return nil, 0x9000, nil
		}
		c.triesLeft--
		c.verified = false
		if c.triesLeft == 0 {
			return nil, 0x6983, nil
		}
		return nil, 0x63C0 | uint16(c.triesLeft&0x0F), nil

	case 0x22:
		if p.p1 != 0x41 || p.p2 != 0xB6 {
			return nil, 0x6A86, nil
		}
		if !bytes.Equal(p.data, []byte{0x84, 0x01, 0x01, 0x80, 0x01, 0x42}) {
			return nil, 0x6A88, nil
		}
		c.envSet = true
		return nil, 0x9000, nil

	case 0x2A:
		switch {
		case p.p1 == 0x90 && p.p2 == 0xA0:
			if !c.envSet {
				return nil, 0x6985, nil
			}
			if len(p.data) != 34 || p.data[0] != 0x90 || p.data[1] != 0x20 {
				return nil, 0x6A80, nil
			}
			c.digest = append([]byte(nil), p.data[2:]...)
			return nil, 0x9000, nil
		case p.p1 == 0x9E && p.p2 == 0x9A:
			if !c.verified {
				return nil, 0x6982, nil
			}
			if c.digest == nil {
				return nil, 0x6985, nil
			}
			sig, err := rsa.SignPKCS1v15(nil, c.key, crypto.SHA256, c.digest)
			if err != nil {
				return nil, 0, err
			}
			c.digest = nil
			return sig, 0x9000, nil
		}
		return nil, 0x6A86, nil
	}
	return nil, 0x6D00, nil
}
