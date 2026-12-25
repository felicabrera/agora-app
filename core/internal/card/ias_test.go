package card

import (
	"testing"

	"github.com/felicabrera/agora-app/core/internal/apdu"
)

// fakeFile is a card with one certificate file whose reported size can differ
// from the real one.
type fakeFile struct {
	data []byte
	// fci is the answer to selecting the file.
	fci []byte
}

func (f fakeFile) Send(c apdu.Command) (apdu.Response, error) {
	switch c.INS {
	case 0xA4:
		return apdu.Response{Data: f.fci, SW: 0x9000}, nil
	case 0xB0:
		off := int(c.P1)<<8 | int(c.P2)
		if off >= len(f.data) {
			return apdu.Response{SW: 0x6B00}, nil
		}
		if end := off + c.Le; end <= len(f.data) {
			return apdu.Response{Data: f.data[off:end], SW: 0x9000}, nil
		}
		return apdu.Response{Data: f.data[off:], SW: 0x6282}, nil
	}
	return apdu.Response{SW: 0x6D00}, nil
}

// sequence returns a DER SEQUENCE of n bytes in total, with a four-byte header.
func sequence(n int) []byte {
	body := n - 4
	return append([]byte{0x30, 0x82, byte(body >> 8), byte(body & 0xFF)}, make([]byte, body)...) // #nosec G115 -- a few KB
}

func TestCertificateWithOverstatedSize(t *testing.T) {
	// The file size says 1,027 bytes. The real certificate has 1,020, four reads
	// of exactly 255 bytes, so the next read would fall past the end of the file.
	fci := []byte{0x62, 0x04, 0x80, 0x02, 0x04, 0x03}
	whole := sequence(1020)

	got, err := IAS{Ch: fakeFile{data: whole, fci: fci}}.Certificate()
	if err != nil || len(got) != len(whole) {
		t.Fatalf("complete certificate: %d bytes, %v", len(got), err)
	}

	got, err = IAS{Ch: fakeFile{data: whole[:1000], fci: fci}}.Certificate()
	if err == nil || got != nil {
		t.Fatalf("truncated certificate: %d bytes, %v; want an error", len(got), err)
	}
}
