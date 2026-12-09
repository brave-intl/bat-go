// Package pindialer contains a basic implementation of a pinned HTTPS dialer
package pindialer

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
)

// ContextDialer is a function connecting to the address on the named network
type ContextDialer func(ctx context.Context, network, addr string) (net.Conn, error)

func validateChain(fingerprints []string, connstate tls.ConnectionState) error {
	for _, chain := range connstate.VerifiedChains {
		for _, cert := range chain {
			hash := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
			digest := base64.StdEncoding.EncodeToString(hash[:])
			for _, fingerprint := range fingerprints {
				if digest == fingerprint {
					return nil
				}
			}
		}
	}
	return errors.New("the server certificate was not valid")
}

// MakeContextDialer returns a ContextDialer that only succeeds on connection to a TLS secured address
// whose verified chain contains at least one of the pinned SPKI fingerprints. Pass backup pins so a
// planned CA change does not take the client down.
func MakeContextDialer(fingerprints ...string) ContextDialer {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := tls.Dial(network, addr, nil)
		if err != nil {
			return c, err
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("context completed")
		default:
			if err := validateChain(fingerprints, c.ConnectionState()); err != nil {
				return nil, fmt.Errorf("failed to validate certificate chain: %w", err)
			}
		}
		return c, nil
	}
}

// GetFingerprints is a helper for getting the fingerprint needed to update pins
func GetFingerprints(c *tls.Conn) (map[string]string, error) {
	connstate := c.ConnectionState()

	if len(connstate.VerifiedChains) < 1 {
		return nil, errors.New("no valid verified chain found")
	}
	prints := make(map[string]string)

	for _, chain := range connstate.VerifiedChains {
		for _, node := range chain {
			hash := sha256.Sum256(node.RawSubjectPublicKeyInfo)
			digest := base64.StdEncoding.EncodeToString(hash[:])
			prints[node.Issuer.String()] = digest
		}
	}

	return prints, nil
}
