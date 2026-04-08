package store

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

func newID(prefix string) string {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		panic(fmt.Errorf("generate id: %w", err))
	}

	return prefix + "_" + hex.EncodeToString(raw[:])
}
