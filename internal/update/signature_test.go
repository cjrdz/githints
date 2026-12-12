package update

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

// testKey is a throwaway minisign key, built the way `minisign -G` lays one
// out: the public key line is "Ed" | key id | key.
type testKey struct {
	id     [keyIDLen]byte
	priv   ed25519.PrivateKey
	public string // the base64 line of the .pub file
}

func newTestKey(t *testing.T) testKey {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var k testKey
	if _, err := rand.Read(k.id[:]); err != nil {
		t.Fatal(err)
	}
	k.priv = priv
	k.public = base64.StdEncoding.EncodeToString(append(append([]byte(algEd), k.id[:]...), pub...))
	return k
}

// sign writes a signature file as `minisign -S -l` does.
func (k testKey) sign(msg []byte, trusted string) []byte {
	s := ed25519.Sign(k.priv, msg)
	body := append(append([]byte(algEd), k.id[:]...), s...)
	global := ed25519.Sign(k.priv, append(bytes.Clone(s), trusted...))
	return []byte(fmt.Sprintf("untrusted comment: signature from minisign secret key\n%s\ntrusted comment: %s\n%s\n",
		base64.StdEncoding.EncodeToString(body), trusted, base64.StdEncoding.EncodeToString(global)))
}

func TestVerifySignature(t *testing.T) {
	k := newTestKey(t)
	msg := []byte("abc  githints_0.7.0_linux_amd64.tar.gz\n")
	good := k.sign(msg, "timestamp:1700000000\tfile:checksums.txt")
	if err := verifySignature(msg, good, []string{k.public}); err != nil {
		t.Fatalf("a good signature: %v", err)
	}
	// CRLF line endings (a file passed through Windows) still verify.
	if err := verifySignature(msg, bytes.ReplaceAll(good, []byte("\n"), []byte("\r\n")), []string{k.public}); err != nil {
		t.Errorf("CRLF signature: %v", err)
	}
	// Any of several trusted keys, for rotation.
	if err := verifySignature(msg, good, []string{newTestKey(t).public, k.public}); err != nil {
		t.Errorf("second of two keys: %v", err)
	}

	lines := strings.Split(string(good), "\n")
	body, _ := base64.StdEncoding.DecodeString(lines[1])
	withAlg := func(alg string) []byte {
		b := append([]byte(alg), body[2:]...)
		l := append([]string(nil), lines...)
		l[1] = base64.StdEncoding.EncodeToString(b)
		return []byte(strings.Join(l, "\n"))
	}
	flip := func(i int) []byte {
		b := bytes.Clone(msg)
		b[i] ^= 1
		return b
	}
	for _, tc := range []struct {
		name     string
		msg, sig []byte
		keys     []string
		want     string
	}{
		{"no built-in key", msg, good, nil, "no release signing key"},
		{"one byte of checksums.txt changed", flip(0), good, []string{k.public}, "does not match"},
		{"last byte changed", flip(len(msg) - 1), good, []string{k.public}, "does not match"},
		{"unknown key", msg, good, []string{newTestKey(t).public}, "does not trust"},
		{"prehashed mode", msg, withAlg(algEdHash), []string{k.public}, "minisign -S -l"},
		{"unknown algorithm", msg, withAlg("Xx"), []string{k.public}, "unknown signature algorithm"},
		{"three lines", msg, []byte(strings.Join(lines[:3], "\n")), []string{k.public}, "malformed"},
		{"not base64", msg, []byte("untrusted comment: x\n!!!\ntrusted comment: x\nAAAA\n"), []string{k.public}, "malformed"},
		{"empty", msg, nil, []string{k.public}, "malformed"},
		{"bad built-in key", msg, good, []string{"not a key"}, "built-in release key"},
	} {
		if err := verifySignature(tc.msg, tc.sig, tc.keys); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
}

// TestReleaseKeysParse keeps a malformed or missing key out of a build: with
// none, `githints update` refuses every release.
func TestReleaseKeysParse(t *testing.T) {
	if len(releaseKeys) == 0 {
		t.Fatal("releaseKeys is empty: githints update would refuse every release")
	}
	seen := map[[keyIDLen]byte]bool{}
	for _, line := range releaseKeys {
		k, err := parsePublicKey(line)
		if err != nil {
			t.Fatalf("release key %q: %v", line, err)
		}
		if seen[k.id] {
			t.Errorf("release key id %X listed twice", reverse(k.id))
		}
		seen[k.id] = true
	}
}

// TestScriptsAndReleaseConfigAgreeOnSigning keeps the install scripts on a key
// this build trusts, and releases drafted until they are signed: a release
// published before its signature exists is one `githints update` refuses.
func TestScriptsAndReleaseConfigAgreeOnSigning(t *testing.T) {
	trusted := map[string]bool{}
	for _, k := range releaseKeys {
		trusted[k] = true
	}
	for script, re := range map[string]*regexp.Regexp{
		"../../install.sh":  regexp.MustCompile(`(?m)^RELEASE_KEY="([^"]*)"\r?$`),
		"../../install.ps1": regexp.MustCompile(`(?m)^\$ReleaseKey = '([^']*)'\r?$`),
	} {
		data, err := os.ReadFile(script)
		if err != nil {
			t.Fatal(err)
		}
		m := re.FindSubmatch(data)
		if m == nil {
			t.Errorf("%s: no release key line", script)
			continue
		}
		if !trusted[string(m[1])] {
			t.Errorf("%s: release key %q is not one of internal/update's releaseKeys", script, m[1])
		}
	}
	data, err := os.ReadFile("../../.goreleaser.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m)^  draft: true\s*$`).Match(data) {
		t.Error(".goreleaser.yml must publish releases as drafts until scripts/sign-release.sh signs them")
	}
}

// TestVerifiesRealMinisignOutput checks the verifier against `minisign -S -l`
// itself (0.12), signing a test file with the release key, rather than
// against this package's reading of the format. It also pins the key id byte
// order minisign prints.
func TestVerifiesRealMinisignOutput(t *testing.T) {
	msg := []byte("githints signing test\n")
	sig := []byte("untrusted comment: signature from minisign secret key\n" +
		"RWRJmZZ83vnrpLakhp70Qu7LRA9jjWYy8gUtxFG19VU/pUF4o6ICe7Ej35JMfZItuUn2a0UZCV2KzPi42IORsb1GRyUX5fgoLA0=\n" +
		"trusted comment: timestamp:1797117836\tfile:sigtest.txt\n" +
		"rnZsJy6OluDeYIVjSvUhs9o81P8NStOrazyy8nvw3yQyDPVkw5QzSAHIqhwTZpKC+y0MER73TTT+WnbjHhOeBw==\n")
	const pub = "RWRJmZZ83vnrpBT7nt0nOqvLhpFE3GOS2UKGX69zvQVvSlQduHvuv0ZJ"
	if err := verifySignature(msg, sig, []string{pub}); err != nil {
		t.Fatalf("real minisign signature: %v", err)
	}
	k, err := parsePublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%X", reverse(k.id)); got != "A4EBF9DE7C969949" {
		t.Errorf("key id = %s, want A4EBF9DE7C969949 as minisign prints it", got)
	}
	if err := verifySignature([]byte("githints signing test!\n"), sig, []string{pub}); err == nil {
		t.Error("the real signature verified over a different message")
	}
}
