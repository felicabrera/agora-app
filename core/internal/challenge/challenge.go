// Package challenge defines the text the identity card is asked to sign.
//
// The card's key is the same one used for advanced electronic signatures, so
// the card must never sign an opaque digest chosen by a server. The text has
// a fixed, readable format with an ÁGORA prefix, and anything else is refused
// before a PIN is asked for.
package challenge

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"time"
)

// Prefix is the first line of every ÁGORA authentication challenge.
const Prefix = "AGORA-AUTH/v1"

// RemoteChannel and RemoteVerifier go together in remote voting.
const (
	RemoteChannel  = "remoto"   // the channel field of a remote vote
	RemoteVerifier = "servidor" // the verifier field of a remote vote
)

// One field per line, every line ended by "\n", in this order.
var format = regexp.MustCompile(`\AAGORA-AUTH/v1\n` +
	`purpose=authentication\n` +
	`election=[0-9a-f]{1,128}\n` +
	`channel=(remoto|mesa:[A-Za-z0-9._-]{1,64})\n` +
	`verifier=([A-Za-z0-9._-]{1,64})\n` +
	`issued=([0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z)\n` +
	`nonce=[0-9a-f]{64}\n\z`)

// ErrFormat means the text is not an ÁGORA authentication challenge.
var ErrFormat = errors.New("not an ÁGORA authentication challenge")

// Check reports whether msg is a well formed challenge. It does not check
// that it is recent or unused: the verifier that issued it does that.
func Check(msg []byte) error {
	m := format.FindSubmatch(msg)
	if m == nil {
		return ErrFormat
	}
	channel, verifier := string(m[1]), string(m[2])
	// The server verifies remote votes and the ballot box verifies its own.
	if (channel == RemoteChannel) != (verifier == RemoteVerifier) {
		return fmt.Errorf("%w: channel and verifier do not match", ErrFormat)
	}
	if _, err := time.Parse(time.RFC3339, string(m[3])); err != nil {
		return fmt.Errorf("%w: %w", ErrFormat, err)
	}
	return nil
}

// NewTest builds a remote challenge for tests and the test tool. In
// production the server builds it.
func NewTest(now time.Time) ([]byte, error) {
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, "%s\npurpose=authentication\nelection=%s\nchannel=%s\nverifier=%s\nissued=%s\nnonce=%s\n",
		Prefix, "0000", RemoteChannel, RemoteVerifier,
		now.UTC().Format(time.RFC3339), hex.EncodeToString(nonce)), nil
}
