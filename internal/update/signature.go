package update

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// releaseKeys are the minisign public keys a release's checksums.txt may be
// signed with: the second line of a minisign .pub file. The private keys are
// kept offline by the maintainer and never reach CI; see "Signing a release"
// in CONTRIBUTING.md.
//
// To rotate, add the new key here, ship a release signed with the old one,
// then sign with the new key and remove the old one in a later release. A
// binary trusts exactly the keys it was built with.
var releaseKeys = []string{
	"RWRJmZZ83vnrpBT7nt0nOqvLhpFE3GOS2UKGX69zvQVvSlQduHvuv0ZJ", // A4EBF9DE7C969949, from 2026-12
}

// sigName is the signature asset published beside checksums.txt.
const sigName = "checksums.txt.minisig"

// maxSignatureBytes caps the signature download; a minisign signature with
// its comments is a few hundred bytes.
const maxSignatureBytes = 4 << 10

const (
	algEd      = "Ed" // Ed25519 over the message itself (minisign -l, signify)
	algEdHash  = "ED" // Ed25519 over BLAKE2b-512 of the message, minisign's default
	keyIDLen   = 8
	pubKeyLen  = 2 + keyIDLen + ed25519.PublicKeySize
	sigBodyLen = 2 + keyIDLen + ed25519.SignatureSize
)

// publicKey is one trusted key: its minisign key id and Ed25519 key.
type publicKey struct {
	id  [keyIDLen]byte
	key ed25519.PublicKey
}

// parsePublicKey reads the base64 line of a minisign public key.
func parsePublicKey(line string) (publicKey, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(line))
	if err != nil || len(raw) != pubKeyLen || string(raw[:2]) != algEd {
		return publicKey{}, errors.New("not a minisign Ed25519 public key")
	}
	var k publicKey
	copy(k.id[:], raw[2:2+keyIDLen])
	k.key = ed25519.PublicKey(bytes.Clone(raw[2+keyIDLen:]))
	return k, nil
}

// verifySignature checks a minisign signature of msg against keys. The file
// has four lines: an untrusted comment, the signature, a trusted comment and
// a signature over the first signature and the trusted comment. Both
// signatures must verify with the key the signature names. Only the legacy
// algorithm is accepted: the prehashed one needs BLAKE2b, which is not in the
// standard library, and this package takes no dependency to verify releases.
func verifySignature(msg, sig []byte, keys []string) error {
	if len(keys) == 0 {
		return errors.New("this build carries no release signing key")
	}
	lines := strings.Split(strings.TrimRight(string(sig), "\r\n"), "\n")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	if len(lines) != 4 || !strings.HasPrefix(lines[0], "untrusted comment:") {
		return errors.New("malformed signature file")
	}
	body, err := base64.StdEncoding.DecodeString(lines[1])
	if err != nil || len(body) != sigBodyLen {
		return errors.New("malformed signature")
	}
	switch alg := string(body[:2]); alg {
	case algEd:
	case algEdHash:
		return errors.New("signed in minisign's prehashed mode; release signatures are made with `minisign -S -l`")
	default:
		return fmt.Errorf("unknown signature algorithm %q", alg)
	}
	trusted, ok := strings.CutPrefix(lines[2], "trusted comment: ")
	if !ok {
		return errors.New("malformed signature file: no trusted comment")
	}
	global, err := base64.StdEncoding.DecodeString(lines[3])
	if err != nil || len(global) != ed25519.SignatureSize {
		return errors.New("malformed signature file: bad comment signature")
	}

	var id [keyIDLen]byte
	copy(id[:], body[2:2+keyIDLen])
	for _, line := range keys {
		k, err := parsePublicKey(line)
		if err != nil {
			return fmt.Errorf("built-in release key: %w", err)
		}
		if k.id != id {
			continue
		}
		s := body[2+keyIDLen:]
		if !ed25519.Verify(k.key, msg, s) {
			return errors.New("signature does not match checksums.txt")
		}
		if !ed25519.Verify(k.key, append(bytes.Clone(s), trusted...), global) {
			return errors.New("the signature's trusted comment was altered")
		}
		return nil
	}
	return fmt.Errorf("signed with key %X, which this build does not trust", reverse(id))
}

// reverse returns id in the byte order minisign prints key ids in.
func reverse(id [keyIDLen]byte) []byte {
	out := make([]byte, keyIDLen)
	for i, b := range id {
		out[keyIDLen-1-i] = b
	}
	return out
}
