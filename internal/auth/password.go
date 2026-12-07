package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	passwordScheme  = "pbkdf2-sha256"
	passwordVersion = "v=1"

	// MinPasswordLength is the minimum number of characters accepted for a
	// password. Composition rules are intentionally not imposed.
	MinPasswordLength = 12
	// MaxPasswordLength bounds hashing work and request payloads.
	MaxPasswordLength = 1024

	minPasswordIterations = 1_000
	maxPasswordIterations = 10_000_000
	minPasswordSaltLength = 8
	maxPasswordSaltLength = 64
	minPasswordKeyLength  = 16
	maxPasswordKeyLength  = 64
)

// PasswordParams controls PBKDF2-HMAC-SHA256 work factors. Production uses
// DefaultPasswordParams; tests may supply cheaper parameters.
type PasswordParams struct {
	Iterations int
	SaltLength int
	KeyLength  int
}

// DefaultPasswordParams follows current OWASP guidance for PBKDF2-HMAC-SHA256.
var DefaultPasswordParams = PasswordParams{
	Iterations: 600_000,
	SaltLength: 16,
	KeyLength:  32,
}

// ValidatePassword enforces the Phase 01 password policy.
func ValidatePassword(password string) error {
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return fmt.Errorf("%w: must be at least %d characters", ErrWeakPassword, MinPasswordLength)
	}
	if len(password) > MaxPasswordLength {
		return fmt.Errorf("%w: must be at most %d bytes", ErrWeakPassword, MaxPasswordLength)
	}
	if strings.TrimSpace(password) == "" {
		return fmt.Errorf("%w: must not consist only of whitespace", ErrWeakPassword)
	}
	return nil
}

// HashPassword returns an encoded PBKDF2-HMAC-SHA256 hash with a random salt.
func HashPassword(password string, params PasswordParams) (string, error) {
	if err := validatePasswordParams(params); err != nil {
		return "", err
	}

	salt := make([]byte, params.SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("auth: generate password salt: %w", err)
	}
	derived := pbkdf2SHA256([]byte(password), salt, params.Iterations, params.KeyLength)

	return fmt.Sprintf(
		"%s$%s$i=%d$%s$%s",
		passwordScheme,
		passwordVersion,
		params.Iterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(derived),
	), nil
}

// VerifyPassword checks a password against an encoded hash. The returned error
// indicates a malformed or unsupported encoded hash, not a wrong password.
func VerifyPassword(password, encoded string) (bool, error) {
	params, salt, expected, err := parsePasswordHash(encoded)
	if err != nil {
		return false, err
	}
	actual := pbkdf2SHA256([]byte(password), salt, params.Iterations, len(expected))
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

func validatePasswordParams(params PasswordParams) error {
	if params.Iterations < minPasswordIterations || params.Iterations > maxPasswordIterations {
		return fmt.Errorf("auth: password iterations must be between %d and %d", minPasswordIterations, maxPasswordIterations)
	}
	if params.SaltLength < minPasswordSaltLength || params.SaltLength > maxPasswordSaltLength {
		return fmt.Errorf("auth: password salt length must be between %d and %d", minPasswordSaltLength, maxPasswordSaltLength)
	}
	if params.KeyLength < minPasswordKeyLength || params.KeyLength > maxPasswordKeyLength {
		return fmt.Errorf("auth: password key length must be between %d and %d", minPasswordKeyLength, maxPasswordKeyLength)
	}
	return nil
}

func parsePasswordHash(encoded string) (PasswordParams, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 5 || parts[0] != passwordScheme || parts[1] != passwordVersion {
		return PasswordParams{}, nil, nil, fmt.Errorf("auth: unsupported password hash format")
	}

	iterations, err := parseIterations(parts[2])
	if err != nil {
		return PasswordParams{}, nil, nil, err
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil {
		return PasswordParams{}, nil, nil, fmt.Errorf("auth: decode password salt: %w", err)
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return PasswordParams{}, nil, nil, fmt.Errorf("auth: decode password hash: %w", err)
	}

	params := PasswordParams{
		Iterations: iterations,
		SaltLength: len(salt),
		KeyLength:  len(expected),
	}
	if err := validatePasswordParams(params); err != nil {
		return PasswordParams{}, nil, nil, err
	}
	return params, salt, expected, nil
}

func parseIterations(value string) (int, error) {
	if !strings.HasPrefix(value, "i=") {
		return 0, fmt.Errorf("auth: password hash is missing iteration count")
	}
	number, err := strconv.Atoi(strings.TrimPrefix(value, "i="))
	if err != nil {
		return 0, fmt.Errorf("auth: password hash has an invalid iteration count")
	}
	if number < minPasswordIterations || number > maxPasswordIterations {
		return 0, fmt.Errorf("auth: password iteration count is out of range")
	}
	return number, nil
}

func pbkdf2SHA256(password, salt []byte, iterations, keyLength int) []byte {
	const hashLength = sha256.Size

	blocks := (keyLength + hashLength - 1) / hashLength
	derived := make([]byte, 0, blocks*hashLength)
	var counter [4]byte

	for block := 1; block <= blocks; block++ {
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		binary.BigEndian.PutUint32(counter[:], uint32(block))
		mac.Write(counter[:])
		u := mac.Sum(nil)

		t := make([]byte, len(u))
		copy(t, u)

		for round := 1; round < iterations; round++ {
			mac.Reset()
			mac.Write(u)
			u = mac.Sum(nil)
			for i := range t {
				t[i] ^= u[i]
			}
		}
		derived = append(derived, t...)
	}

	return derived[:keyLength]
}
