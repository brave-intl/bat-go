package pindialer

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"testing"
	"time"
)

func cert(t *testing.T, cn string) *x509.Certificate {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: cn},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func pin(c *x509.Certificate) string {
	h := sha256.Sum256(c.RawSubjectPublicKeyInfo)
	return base64.StdEncoding.EncodeToString(h[:])
}

func TestValidateChainBackupPins(t *testing.T) {
	leaf, oldIntermediate, newIntermediate, root := cert(t, "leaf"), cert(t, "old"), cert(t, "new"), cert(t, "root")
	before := tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{leaf, oldIntermediate, root}}}
	after := tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{leaf, newIntermediate, root}}}

	// only the old intermediate pinned: the chain switch breaks the client
	if err := validateChain([]string{pin(oldIntermediate)}, before); err != nil {
		t.Fatalf("current chain rejected: %v", err)
	}
	if err := validateChain([]string{pin(oldIntermediate)}, after); err == nil {
		t.Fatal("expected single intermediate pin to fail after the chain switch")
	}
	// with a backup root pin the switch is survived
	pins := []string{pin(oldIntermediate), pin(root)}
	if err := validateChain(pins, before); err != nil {
		t.Fatal(err)
	}
	if err := validateChain(pins, after); err != nil {
		t.Fatalf("backup pin did not survive the chain switch: %v", err)
	}
	// nothing pinned matches: still rejected
	if err := validateChain([]string{pin(cert(t, "other"))}, after); err == nil {
		t.Fatal("unrelated pin accepted")
	}
}
