package domain

import (
	"crypto/rand"
	"math/big"
)

// GeneratePasscode returns a cryptographically random, human-readable passcode
// from an unambiguous uppercase alphanumeric alphabet (excluding 0/O/1/I).
func GeneratePasscode(length int) (string, error) {
	const alphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	out := make([]byte, length)
	max := big.NewInt(int64(len(alphabet)))
	for i := range length {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = alphabet[n.Int64()]
	}
	return string(out), nil
}
