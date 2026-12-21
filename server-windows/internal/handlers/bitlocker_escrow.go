package handlers

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
)

const escrowPrefix = "enc:v1:"

func bitLockerEscrowCipher() (cipher.AEAD, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(os.Getenv("WINDOWS_BITLOCKER_ESCROW_KEY")))
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("BitLocker escrow requires a 32-byte base64 key")
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func sealBitLockerRecovery(hardwareID, recoveryKey string) (string, error) {
	aead, err := bitLockerEscrowCipher()
	if err != nil {
		return "", err
	}
	sealed := aead.Seal(nil, nil, []byte(recoveryKey), []byte(hardwareID))
	return escrowPrefix + base64.RawStdEncoding.EncodeToString(sealed), nil
}

func openBitLockerRecovery(hardwareID, value string) (string, error) {
	aead, err := bitLockerEscrowCipher()
	if err != nil {
		return "", err
	}
	sealed, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(value, escrowPrefix))
	if err != nil {
		return "", err
	}
	raw, err := aead.Open(nil, nil, sealed, []byte(hardwareID))
	return string(raw), err
}
