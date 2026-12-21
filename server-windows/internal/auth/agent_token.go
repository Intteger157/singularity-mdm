package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
)

const (
	// AgentTokenPrefix prefixes freshly minted device secrets.
	AgentTokenPrefix = "win-agt-"

	agentTokenRandomBytes = 32
)

// GenerateAgentToken mints a raw device token and its SHA-256 hex digest.
func GenerateAgentToken() (raw string, hash string, err error) {
	buf := make([]byte, agentTokenRandomBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("read random bytes: %w", err)
	}

	raw = AgentTokenPrefix + hex.EncodeToString(buf)
	return raw, HashAgentToken(raw), nil
}

// HashAgentToken returns the lowercase hex SHA-256 digest of a raw agent token.
func HashAgentToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// IsLegacyAgentToken reports whether raw is the deprecated shared fleet token.
func IsLegacyAgentToken(raw string) bool {
	legacy := strings.TrimSpace(os.Getenv("LEGACY_AGENT_TOKEN"))
	return legacy != "" && !IsSecureAgentToken(legacy) &&
		subtle.ConstantTimeCompare([]byte(strings.TrimSpace(raw)), []byte(legacy)) == 1
}

// IsSecureAgentToken reports whether raw looks like a per-device agent token.
func IsSecureAgentToken(raw string) bool {
	raw = strings.TrimSpace(raw)
	return strings.HasPrefix(raw, AgentTokenPrefix) && len(raw) > len(AgentTokenPrefix)
}

// MatchAgentToken checks a per-device credential against its stored hash.
func MatchAgentToken(raw, hash string) bool {
	return subtle.ConstantTimeCompare([]byte(HashAgentToken(raw)), []byte(hash)) == 1
}

// AllowLegacyAgentTokens enables the migration window only when explicitly configured.
func AllowLegacyAgentTokens() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("ALLOW_LEGACY_AGENT_TOKENS"))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
