package simcard

// The chip side of PACE (ECDH generic mapping on NIST P-384 with AES-256,
// BSI TR-03110 and ICAO 9303 part 11), the parameters Agesic documents for the
// identity card, and of the secure messaging that follows it. It is written
// independently of the library the core uses, so that the tests check one
// against the other.

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/elliptic" //nolint:staticcheck // the generic mapping needs point addition with a custom generator
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- ICAO 9303 derives the MRZ key with SHA-1
	"crypto/sha256"
	"crypto/subtle"
	"math/big"

	"github.com/aead/cmac"
)

// MRZ data of the simulated card.
const (
	DocumentNumber = "SIM000001"
	BirthDate      = "900101"
	ExpiryDate     = "350101"
)

// The MRZ key material: document number, birth date and expiry date, each
// followed by its check digit.
const mrzKey = "SIM0000013" + "9001011" + "3501014"

var (
	// id-PACE-ECDH-GM-AES-CBC-CMAC-256
	paceOID = []byte{0x04, 0x00, 0x7F, 0x00, 0x07, 0x02, 0x02, 0x04, 0x02, 0x04}
	// EF.CardAccess: SET { SEQUENCE { OID, version 2, parameter 15 (P-384) } }
	cardAccess = append(append([]byte{0x31, 0x14, 0x30, 0x12, 0x06, 0x0A}, paceOID...), 0x02, 0x01, 0x02, 0x02, 0x01, 0x0F)
)

var curve = elliptic.P384()

type point struct{ x, y *big.Int }

type nfc struct {
	accessSelected bool

	nonce           []byte
	mapped          point
	ownPub, peerPub []byte
	ksEnc, ksMac    []byte
	open            bool
	ssc             [16]byte
}

// NewNFC builds a simulated card with a contactless chip.
func NewNFC() (*Card, error) {
	c, err := New()
	if err != nil {
		return nil, err
	}
	c.nfc = &nfc{}
	return c, nil
}

func kdf(secret []byte, counter byte) []byte {
	h := sha256.New()
	h.Write(secret)
	h.Write([]byte{0, 0, 0, counter})
	return h.Sum(nil)
}

func mac(key, data []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cmac.Sum(data, block, 8)
}

func pad(b []byte) []byte {
	out := append(append([]byte(nil), b...), 0x80)
	for len(out)%aes.BlockSize != 0 {
		out = append(out, 0)
	}
	return out
}

// tlv encodes one BER-TLV with a one byte tag.
func tlv(tag byte, value []byte) []byte {
	out := []byte{tag}
	switch n := len(value); {
	case n < 0x80:
		out = append(out, byte(n)) // #nosec G115 -- below 128
	case n < 0x100:
		out = append(out, 0x81, byte(n)) // #nosec G115 -- below 256
	default:
		out = append(out, 0x82, byte(n>>8), byte(n&0xFF)) // #nosec G115 -- simulator data is a few KB
	}
	return append(out, value...)
}

// next splits the first one byte tag TLV off b.
func next(b []byte) (tag byte, value, rest []byte, ok bool) {
	if len(b) < 2 {
		return 0, nil, nil, false
	}
	tag, b = b[0], b[1:]
	n := int(b[0])
	b = b[1:]
	switch {
	case n == 0x81 && len(b) >= 1:
		n, b = int(b[0]), b[1:]
	case n == 0x82 && len(b) >= 2:
		n, b = int(b[0])<<8|int(b[1]), b[2:]
	case n >= 0x80:
		return 0, nil, nil, false
	}
	if n > len(b) {
		return 0, nil, nil, false
	}
	return tag, b[:n], b[n:], true
}

// authData returns the value of tag inside the dynamic authentication data 7C.
func authData(data []byte, tag byte) ([]byte, bool) {
	t, v, _, ok := next(data)
	if !ok || t != 0x7C {
		return nil, false
	}
	t, v, _, ok = next(v)
	return v, ok && t == tag
}

func (n *nfc) transceive(c *Card, raw []byte) ([]byte, error) {
	p, ok := parse(raw)
	if !ok {
		return sw(nil, 0x6700), nil
	}
	if p.ins == 0xC0 {
		return c.getResponse(p), nil
	}
	if p.cla&0x0C == 0x0C {
		return n.secure(c, p)
	}
	if n.open {
		return sw(nil, 0x6982), nil // after PACE only protected commands
	}
	switch p.ins {
	case 0xA4:
		if p.p1 == 0x04 || bytes.Equal(p.data, []byte{0xB0, 0x01}) {
			return sw(nil, 0x6982), nil // the application is behind PACE
		}
		n.accessSelected = bytes.Equal(p.data, []byte{0x01, 0x1C})
		if !n.accessSelected && p.data != nil && !bytes.Equal(p.data, []byte{0x3F, 0x00}) {
			return sw(nil, 0x6A82), nil
		}
		return sw(nil, 0x9000), nil
	case 0xB0:
		off := int(p.p1)<<8 | int(p.p2)
		if !n.accessSelected || off >= len(cardAccess) {
			return sw(nil, 0x6A82), nil
		}
		le := p.le
		if le <= 0 {
			le = 256
		}
		return sw(cardAccess[off:min(off+le, len(cardAccess))], 0x9000), nil
	case 0x22:
		return sw(nil, 0x9000), nil // MSE:Set AT
	case 0x86:
		return n.authenticate(p.data)
	}
	return sw(nil, 0x6982), nil
}

// authenticate runs the four GENERAL AUTHENTICATE steps of PACE.
func (n *nfc) authenticate(data []byte) ([]byte, error) {
	switch {
	case bytes.Equal(data, []byte{0x7C, 0x00}): // encrypted nonce
		n.nonce = make([]byte, aes.BlockSize)
		if _, err := rand.Read(n.nonce); err != nil {
			return nil, err
		}
		k := sha1.Sum([]byte(mrzKey)) // #nosec G401 -- as ICAO 9303 specifies
		block, err := aes.NewCipher(kdf(k[:], 3))
		if err != nil {
			return nil, err
		}
		enc := make([]byte, len(n.nonce))
		cipher.NewCBCEncrypter(block, make([]byte, aes.BlockSize)).CryptBlocks(enc, n.nonce) // #nosec G407 -- PACE encrypts its one time nonce with a zero IV
		return sw(tlv(0x7C, tlv(0x80, enc)), 0x9000), nil

	default:
		if peer, ok := authData(data, 0x81); ok { // mapping
			return n.mapNonce(peer)
		}
		if peer, ok := authData(data, 0x83); ok { // key agreement
			return n.agree(peer)
		}
		if token, ok := authData(data, 0x85); ok { // mutual authentication
			return n.mutual(token)
		}
		return sw(nil, 0x6A80), nil
	}
}

// decode reads an uncompressed point, reporting whether it is on the curve.
func decode(b []byte) (point, bool) {
	x, y := elliptic.Unmarshal(curve, b) //nolint:staticcheck // see the import
	return point{x, y}, x != nil
}

func encode(p point) []byte { return elliptic.Marshal(curve, p.x, p.y) } //nolint:staticcheck // see the import

func scalar() ([]byte, error) {
	k := make([]byte, 40)
	if _, err := rand.Read(k); err != nil {
		return nil, err
	}
	return k, nil
}

func (n *nfc) mapNonce(peer []byte) ([]byte, error) {
	term, ok := decode(peer)
	if !ok || n.nonce == nil {
		return sw(nil, 0x6A80), nil
	}
	d, err := scalar()
	if err != nil {
		return nil, err
	}
	var own, shared, sg point
	own.x, own.y = curve.ScalarBaseMult(d)                             //nolint:staticcheck // see the import
	shared.x, shared.y = curve.ScalarMult(term.x, term.y, d)           //nolint:staticcheck // see the import
	sg.x, sg.y = curve.ScalarBaseMult(n.nonce)                         //nolint:staticcheck // see the import
	n.mapped.x, n.mapped.y = curve.Add(sg.x, sg.y, shared.x, shared.y) //nolint:staticcheck // see the import
	return sw(tlv(0x7C, tlv(0x82, encode(own))), 0x9000), nil
}

func (n *nfc) agree(peer []byte) ([]byte, error) {
	term, ok := decode(peer)
	if !ok || n.mapped.x == nil {
		return sw(nil, 0x6A80), nil
	}
	d, err := scalar()
	if err != nil {
		return nil, err
	}
	var own point
	own.x, own.y = curve.ScalarMult(n.mapped.x, n.mapped.y, d) //nolint:staticcheck // see the import
	x, _ := curve.ScalarMult(term.x, term.y, d)                //nolint:staticcheck // see the import
	secret := x.FillBytes(make([]byte, 48))
	n.ownPub, n.peerPub = encode(own), append([]byte(nil), peer...)
	n.ksEnc, n.ksMac = kdf(secret, 1), kdf(secret, 2)
	return sw(tlv(0x7C, tlv(0x84, n.ownPub)), 0x9000), nil
}

func (n *nfc) token(pub []byte) ([]byte, error) {
	body := append(tlv(0x06, paceOID), tlv(0x86, pub)...)
	return mac(n.ksMac, append([]byte{0x7F, 0x49, byte(len(body))}, body...)) // #nosec G115 -- an OID and a point, below 128
}

func (n *nfc) mutual(got []byte) ([]byte, error) {
	if n.ksMac == nil {
		return sw(nil, 0x6985), nil
	}
	want, err := n.token(n.ownPub)
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare(got, want) != 1 {
		return sw(nil, 0x6300), nil // wrong MRZ data
	}
	own, err := n.token(n.peerPub)
	if err != nil {
		return nil, err
	}
	n.open, n.ssc = true, [16]byte{}
	return sw(tlv(0x7C, tlv(0x86, own)), 0x9000), nil
}

func (n *nfc) increment() {
	for i := len(n.ssc) - 1; i >= 0; i-- {
		n.ssc[i]++
		if n.ssc[i] != 0 {
			return
		}
	}
}

func (n *nfc) crypt(data []byte, encrypt bool) ([]byte, error) {
	block, err := aes.NewCipher(n.ksEnc)
	if err != nil {
		return nil, err
	}
	iv := make([]byte, aes.BlockSize)
	block.Encrypt(iv, n.ssc[:])
	out := make([]byte, len(data))
	if encrypt {
		cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, data)
	} else {
		cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, data)
	}
	return out, nil
}

// secure unprotects a command, runs it and protects the answer.
func (n *nfc) secure(c *Card, p command) ([]byte, error) {
	if !n.open {
		return sw(nil, 0x6987), nil
	}
	if c.ShortOnly && p.le > 256 {
		return sw(nil, 0x6700), nil // refused before secure messaging
	}
	n.increment()

	var enc, le, got, macInput []byte
	for rest := p.data; len(rest) > 0; {
		tag, value, after, ok := next(rest)
		if !ok {
			return sw(nil, 0x6988), nil
		}
		switch tag {
		case 0x87:
			enc = value
			macInput = append(macInput, rest[:len(rest)-len(after)]...)
		case 0x97:
			le = value
			macInput = append(macInput, rest[:len(rest)-len(after)]...)
		case 0x8E:
			got = value
		default:
			return sw(nil, 0x6988), nil
		}
		rest = after
	}
	in := append(append([]byte(nil), n.ssc[:]...), pad([]byte{0x0C, p.ins, p.p1, p.p2})...)
	in = pad(append(in, macInput...))
	want, err := mac(n.ksMac, in)
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare(got, want) != 1 {
		n.open = false
		return sw(nil, 0x6988), nil
	}

	plain := command{ins: p.ins, p1: p.p1, p2: p.p2, le: -1}
	if len(enc) > 1 {
		data, derr := n.crypt(enc[1:], false)
		if derr != nil {
			return nil, derr
		}
		i := bytes.LastIndexByte(data, 0x80)
		if i < 0 {
			return sw(nil, 0x6988), nil
		}
		plain.data = data[:i]
	}
	switch len(le) {
	case 1:
		if plain.le = int(le[0]); plain.le == 0 {
			plain.le = 256
		}
	case 2:
		if plain.le = int(le[0])<<8 | int(le[1]); plain.le == 0 {
			plain.le = 65536
		}
	}
	data, status, err := c.ias(plain)
	if err != nil {
		return nil, err
	}

	n.increment()
	var body []byte
	if len(data) > 0 {
		sealed, serr := n.crypt(pad(data), true)
		if serr != nil {
			return nil, serr
		}
		body = tlv(0x87, append([]byte{0x01}, sealed...))
	}
	body = append(body, tlv(0x99, []byte{byte(status >> 8), byte(status & 0xFF)})...) // #nosec G115 -- two halves of a status word
	tag, err := mac(n.ksMac, pad(append(append([]byte(nil), n.ssc[:]...), body...)))
	if err != nil {
		return nil, err
	}
	body = append(body, tlv(0x8E, tag)...)

	// A short command cannot receive more than 256 bytes at once.
	outerLe := p.le
	if outerLe <= 0 {
		outerLe = 256
	}
	if len(body) > outerLe {
		c.pending = body[outerLe:]
		return sw(body[:outerLe], 0x6100|uint16(min(len(c.pending), 256)&0xFF)), nil
	}
	// The final status is repeated unprotected, as real chips do. For a
	// chained answer the last part ends in 9000.
	return sw(body, status), nil
}
