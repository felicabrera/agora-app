package challenge

import (
	"strings"
	"testing"
	"time"
)

const nonce = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

const valid = "AGORA-AUTH/v1\npurpose=authentication\nelection=0a1b\nchannel=remoto\nverifier=servidor\nissued=2026-12-23T14:00:00Z\nnonce=" + nonce + "\n"

func TestCheckAccepts(t *testing.T) {
	urn := strings.Replace(strings.Replace(valid, "channel=remoto", "channel=mesa:12", 1), "verifier=servidor", "verifier=urna-01", 1)
	built, err := NewTest(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for name, msg := range map[string]string{"remote": valid, "ballot box": urn, "built": string(built)} {
		if err := Check([]byte(msg)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCheckRefuses(t *testing.T) {
	change := func(old, new string) string { return strings.Replace(valid, old, new, 1) }
	for name, msg := range map[string]string{
		"empty":               "",
		"a bare digest":       strings.Repeat("\x01", 32),
		"another prefix":      change("AGORA-AUTH/v1", "AGORA-AUTH/v2"),
		"prefix of the POC":   change("AGORA-AUTH/v1", "AGORA-AUTH-POC/v1"),
		"another purpose":     change("purpose=authentication", "purpose=signature"),
		"missing last break":  strings.TrimSuffix(valid, "\n"),
		"trailing text":       valid + "extra=1\n",
		"leading text":        "x" + valid,
		"windows line breaks": strings.ReplaceAll(valid, "\n", "\r\n"),
		"short nonce":         change(nonce, nonce[:62]),
		"bad date":            change("2026-12-23T14:00:00Z", "2026-13-40T14:00:00Z"),
		"remote to urn":       change("verifier=servidor", "verifier=urna-01"),
		"urn to server":       change("channel=remoto", "channel=mesa:1"),
	} {
		if err := Check([]byte(msg)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
