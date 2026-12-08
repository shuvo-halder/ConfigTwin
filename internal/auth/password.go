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

	"golang.org/x/crypto/argon2"
)

const (
	// argon2Scheme is the current password hash scheme. The PHC-style encoding
	// keeps the cost parameters alongside the hash so they can be migrated.
	argon2Scheme  = "argon2id"
	argon2Version = "v=19"

	// pbkdf2Scheme is the legacy Phase 01/02 scheme. It is still verified so an
	// existing administrator is not locked out, then upgraded on login.
	pbkdf2Scheme  = "pbkdf2-sha256"
	pbkdf2Version = "v=1"

	// MinPasswordLength is the minimum number of characters accepted for a
	// password. Composition rules are intentionally not imposed.
	MinPasswordLength = 12
	// MaxPasswordLength bounds hashing work and request payloads.
	MaxPasswordLength = 1024

	// Argon2id parameter bounds. Defaults follow OWASP guidance; the floor also
	// keeps cheap test parameters from being mistaken for production settings.
	minArgon2Memory      = 8 * 1024 // 8 MiB, expressed in KiB
	maxArgon2Memory      = 1024 * 1024
	minArgon2Iterations  = 1
	maxArgon2Iterations  = 10
	minArgon2Parallelism = 1
	maxArgon2Parallelism = 16

	minPasswordSaltLength = 8
	maxPasswordSaltLength = 64
	minPasswordKeyLength  = 16
	maxPasswordKeyLength  = 64

	// Legacy PBKDF2 bounds are retained for verification only.
	minPBKDF2Iterations = 1_000
	maxPBKDF2Iterations = 10_000_000
)

// PasswordParams controls Argon2id work factors. Production uses
// DefaultPasswordParams; tests may supply cheaper parameters.
type PasswordParams struct {
	Memory      uint32
	Iterations  uint32
	Parallelism uint8
	SaltLength  int
	KeyLength   int
}

// DefaultPasswordParams follows OWASP guidance for Argon2id: 19 MiB of memory,
// two passes, one lane, a 128-bit salt, and a 256-bit derived key.
var DefaultPasswordParams = PasswordParams{
	Memory:      19 * 1024,
	Iterations:  2,
	Parallelism: 1,
	SaltLength:  16,
	KeyLength:   32,
}

// ValidatePassword enforces the password policy.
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

// HashPassword returns an encoded Argon2id hash with a random salt.
func HashPassword(password string, params PasswordParams) (string, error) {
	if err := validatePasswordParams(params); err != nil {
		return "", err
	}

	salt := make([]byte, params.SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("auth: generate password salt: %w", err)
	}
	derived := argon2.IDKey(
		[]byte(password), salt, params.Iterations, params.Memory, params.Parallelism, uint32(params.KeyLength),
	)

	return fmt.Sprintf(
		"$%s$%s$m=%d,t=%d,p=%d$%s$%s",
		argon2Scheme,
		argon2Version,
		params.Memory,
		params.Iterations,
		params.Parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(derived),
	), nil
}

// VerifyPassword checks a password against an encoded hash. It accepts the
// current Argon2id format and the legacy PBKDF2 format. The returned error
// indicates a malformed or unsupported encoded hash, not a wrong password.
func VerifyPassword(password, encoded string) (bool, error) {
	switch {
	case strings.HasPrefix(encoded, "$"+argon2Scheme+"$"):
		return verifyArgon2id(password, encoded)
	case strings.HasPrefix(encoded, pbkdf2Scheme+"$"):
		return verifyPBKDF2(password, encoded)
	default:
		return false, fmt.Errorf("auth: unsupported password hash format")
	}
}

// needsRehash reports whether encoded uses anything other than the supplied
// current parameters. Legacy PBKDF2 hashes always need an upgrade.
func needsRehash(encoded string, current PasswordParams) bool {
	if !strings.HasPrefix(encoded, "$"+argon2Scheme+"$") {
		return true
	}

	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[2] != argon2Version {
		return true
	}
	params, err := parseArgon2Params(parts[3])
	if err != nil {
		return true
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return true
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return true
	}
	params.SaltLength = len(salt)
	params.KeyLength = len(expected)
	return params != current
}

func verifyArgon2id(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != argon2Scheme {
		return false, fmt.Errorf("auth: unsupported password hash format")
	}
	if parts[2] != argon2Version {
		return false, fmt.Errorf("auth: unsupported password hash version")
	}

	params, err := parseArgon2Params(parts[3])
	if err != nil {
		return false, err
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, fmt.Errorf("auth: decode password salt: %w", err)
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, fmt.Errorf("auth: decode password hash: %w", err)
	}
	params.SaltLength = len(salt)
	params.KeyLength = len(expected)
	if err := validatePasswordParams(params); err != nil {
		return false, err
	}

	actual := argon2.IDKey(
		[]byte(password), salt, params.Iterations, params.Memory, params.Parallelism, uint32(len(expected)),
	)
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

func verifyPBKDF2(password, encoded string) (bool, error) {
	params, salt, expected, err := parsePBKDF2Hash(encoded)
	if err != nil {
		return false, err
	}
	actual := pbkdf2SHA256([]byte(password), salt, params.Iterations, len(expected))
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

func validatePasswordParams(params PasswordParams) error {
	if params.Memory < minArgon2Memory || params.Memory > maxArgon2Memory {
		return fmt.Errorf("auth: argon2id memory must be between %d and %d KiB", minArgon2Memory, maxArgon2Memory)
	}
	if params.Iterations < minArgon2Iterations || params.Iterations > maxArgon2Iterations {
		return fmt.Errorf("auth: argon2id iterations must be between %d and %d", minArgon2Iterations, maxArgon2Iterations)
	}
	if params.Parallelism < minArgon2Parallelism || params.Parallelism > maxArgon2Parallelism {
		return fmt.Errorf("auth: argon2id parallelism must be between %d and %d", minArgon2Parallelism, maxArgon2Parallelism)
	}
	if params.SaltLength < minPasswordSaltLength || params.SaltLength > maxPasswordSaltLength {
		return fmt.Errorf("auth: password salt length must be between %d and %d", minPasswordSaltLength, maxPasswordSaltLength)
	}
	if params.KeyLength < minPasswordKeyLength || params.KeyLength > maxPasswordKeyLength {
		return fmt.Errorf("auth: password key length must be between %d and %d", minPasswordKeyLength, maxPasswordKeyLength)
	}
	return nil
}

// parseArgon2Params parses the m/t/p cost parameters. Salt and key lengths are
// not part of the parameter string, so the caller validates the complete set
// after decoding the salt and hash.
func parseArgon2Params(raw string) (PasswordParams, error) {
	var params PasswordParams
	seen := make(map[string]bool)
	for _, field := range strings.Split(raw, ",") {
		key, value, found := strings.Cut(field, "=")
		if !found {
			return PasswordParams{}, fmt.Errorf("auth: malformed argon2id parameters")
		}
		if seen[key] {
			return PasswordParams{}, fmt.Errorf("auth: duplicate argon2id parameter %q", key)
		}
		seen[key] = true

		number, err := strconv.ParseUint(value, 10, 32)
		if err != nil {
			return PasswordParams{}, fmt.Errorf("auth: invalid argon2id parameter %q", key)
		}
		switch key {
		case "m":
			params.Memory = uint32(number)
		case "t":
			params.Iterations = uint32(number)
		case "p":
			if number > 255 {
				return PasswordParams{}, fmt.Errorf("auth: invalid argon2id parallelism")
			}
			params.Parallelism = uint8(number)
		default:
			return PasswordParams{}, fmt.Errorf("auth: unknown argon2id parameter %q", key)
		}
	}
	if !seen["m"] || !seen["t"] || !seen["p"] {
		return PasswordParams{}, fmt.Errorf("auth: argon2id hash is missing cost parameters")
	}
	if params.Memory < minArgon2Memory || params.Memory > maxArgon2Memory {
		return PasswordParams{}, fmt.Errorf("auth: argon2id memory must be between %d and %d KiB", minArgon2Memory, maxArgon2Memory)
	}
	if params.Iterations < minArgon2Iterations || params.Iterations > maxArgon2Iterations {
		return PasswordParams{}, fmt.Errorf("auth: argon2id iterations must be between %d and %d", minArgon2Iterations, maxArgon2Iterations)
	}
	if params.Parallelism < minArgon2Parallelism || params.Parallelism > maxArgon2Parallelism {
		return PasswordParams{}, fmt.Errorf("auth: argon2id parallelism must be between %d and %d", minArgon2Parallelism, maxArgon2Parallelism)
	}
	return params, nil
}

type pbkdf2Params struct {
	Iterations int
}

func parsePBKDF2Hash(encoded string) (pbkdf2Params, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 5 || parts[0] != pbkdf2Scheme || parts[1] != pbkdf2Version {
		return pbkdf2Params{}, nil, nil, fmt.Errorf("auth: unsupported password hash format")
	}

	iterations, err := parsePBKDF2Iterations(parts[2])
	if err != nil {
		return pbkdf2Params{}, nil, nil, err
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil {
		return pbkdf2Params{}, nil, nil, fmt.Errorf("auth: decode password salt: %w", err)
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return pbkdf2Params{}, nil, nil, fmt.Errorf("auth: decode password hash: %w", err)
	}

	if len(salt) < minPasswordSaltLength || len(salt) > maxPasswordSaltLength {
		return pbkdf2Params{}, nil, nil, fmt.Errorf("auth: password salt length is out of range")
	}
	if len(expected) < minPasswordKeyLength || len(expected) > maxPasswordKeyLength {
		return pbkdf2Params{}, nil, nil, fmt.Errorf("auth: password key length is out of range")
	}
	return pbkdf2Params{Iterations: iterations}, salt, expected, nil
}

func parsePBKDF2Iterations(value string) (int, error) {
	if !strings.HasPrefix(value, "i=") {
		return 0, fmt.Errorf("auth: password hash is missing iteration count")
	}
	number, err := strconv.Atoi(strings.TrimPrefix(value, "i="))
	if err != nil {
		return 0, fmt.Errorf("auth: password hash has an invalid iteration count")
	}
	if number < minPBKDF2Iterations || number > maxPBKDF2Iterations {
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
