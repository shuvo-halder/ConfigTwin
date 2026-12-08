package auth

import (
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"
)

func TestPBKDF2SHA256KnownVectors(t *testing.T) {
	tests := []struct {
		iterations int
		want       string
	}{
		{1, "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b"},
		{2, "ae4d0c95af6b46d32d0adff928f06dd02a303f8ef3c251dfd6e2d85a95474c43"},
	}

	for _, test := range tests {
		got := hex.EncodeToString(pbkdf2SHA256([]byte("password"), []byte("salt"), test.iterations, 32))
		if got != test.want {
			t.Errorf("pbkdf2SHA256(iterations=%d) = %s, want %s", test.iterations, got, test.want)
		}
	}
}

func TestPasswordHashRoundTrip(t *testing.T) {
	params := testPasswordParams()
	encoded, err := HashPassword("correct horse battery staple", params)
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	if strings.Contains(encoded, "correct horse battery staple") {
		t.Fatal("encoded hash contains the plaintext password")
	}

	ok, err := VerifyPassword("correct horse battery staple", encoded)
	if err != nil {
		t.Fatalf("VerifyPassword() error = %v", err)
	}
	if !ok {
		t.Fatal("VerifyPassword() = false for the correct password")
	}

	ok, err = VerifyPassword("wrong password", encoded)
	if err != nil {
		t.Fatalf("VerifyPassword() error = %v", err)
	}
	if ok {
		t.Fatal("VerifyPassword() = true for a wrong password")
	}
}

func TestPasswordHashesUseUniqueSalts(t *testing.T) {
	params := testPasswordParams()
	first, err := HashPassword("same password value", params)
	if err != nil {
		t.Fatal(err)
	}
	second, err := HashPassword("same password value", params)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("two hashes of the same password are identical")
	}
}

func TestVerifyPasswordRejectsMalformedHashes(t *testing.T) {
	tests := []string{
		"",
		"plaintext",
		"pbkdf2-sha256$v=1$i=1000$onlyfour",
		"pbkdf2-sha256$v=2$i=1000$c2FsdHNhbHQ$aGFzaGhhc2hoYXNoaGFzaA",
		"pbkdf2-sha256$v=1$i=abc$c2FsdHNhbHQ$aGFzaGhhc2hoYXNoaGFzaA",
		"pbkdf2-sha256$v=1$i=999$c2FsdHNhbHQ$aGFzaGhhc2hoYXNoaGFzaA",
		"pbkdf2-sha256$v=1$i=1000$bad!salt$aGFzaGhhc2hoYXNoaGFzaA",
		"pbkdf2-sha256$v=1$i=1000$c2FsdHNhbHQ$bad!hash",
	}

	for _, encoded := range tests {
		t.Run(encoded, func(t *testing.T) {
			if _, err := VerifyPassword("password", encoded); err == nil {
				t.Fatal("VerifyPassword() returned no error for a malformed hash")
			}
		})
	}
}

func TestHashPasswordValidatesParams(t *testing.T) {
	tests := []PasswordParams{
		{Memory: 0, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32},
		{Memory: 8 * 1024, Iterations: 0, Parallelism: 1, SaltLength: 16, KeyLength: 32},
		{Memory: 8 * 1024, Iterations: 1, Parallelism: 0, SaltLength: 16, KeyLength: 32},
		{Memory: 8 * 1024, Iterations: 1, Parallelism: 1, SaltLength: 4, KeyLength: 32},
		{Memory: 8 * 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 8},
		{Memory: 8 * 1024, Iterations: 11, Parallelism: 1, SaltLength: 16, KeyLength: 32},
	}

	for _, params := range tests {
		if _, err := HashPassword("correct horse battery staple", params); err == nil {
			t.Errorf("HashPassword(%+v) returned no error", params)
		}
	}
}

func TestVerifyLegacyPBKDF2Hash(t *testing.T) {
	// A password hashed by the Phase 01/02 scheme must still verify so the
	// migration to Argon2id does not lock out existing administrators.
	salt := []byte("legacy-salt-1234")
	derived := pbkdf2SHA256([]byte("correct horse battery staple"), salt, 1_000, 32)
	encoded := "pbkdf2-sha256$v=1$i=1000$" +
		base64.RawStdEncoding.EncodeToString(salt) + "$" +
		base64.RawStdEncoding.EncodeToString(derived)

	ok, err := VerifyPassword("correct horse battery staple", encoded)
	if err != nil {
		t.Fatalf("VerifyPassword() error = %v", err)
	}
	if !ok {
		t.Fatal("VerifyPassword() = false for a valid legacy hash")
	}

	ok, err = VerifyPassword("wrong password", encoded)
	if err != nil {
		t.Fatalf("VerifyPassword() error = %v", err)
	}
	if ok {
		t.Fatal("VerifyPassword() = true for a wrong password against a legacy hash")
	}

	if !needsRehash(encoded, testPasswordParams()) {
		t.Fatal("needsRehash() = false for a legacy PBKDF2 hash")
	}
}

func TestArgon2idUsesCurrentParams(t *testing.T) {
	params := testPasswordParams()
	encoded, err := HashPassword("correct horse battery staple", params)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$") {
		t.Errorf("encoded = %q, want an argon2id PHC string", encoded)
	}
	if needsRehash(encoded, params) {
		t.Error("needsRehash() = true for a hash created with the current parameters")
	}
	if !needsRehash(encoded, PasswordParams{
		Memory: 64 * 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32,
	}) {
		t.Error("needsRehash() = false when the current cost parameters differ")
	}
}

func TestValidatePassword(t *testing.T) {
	valid := []string{
		"correct horse battery staple",
		"123456789012",
		"pässwörd-1234",
	}
	for _, password := range valid {
		if err := ValidatePassword(password); err != nil {
			t.Errorf("ValidatePassword(%q) error = %v", password, err)
		}
	}

	invalid := []string{
		"short",
		"            ",
		strings.Repeat("a", MaxPasswordLength+1),
	}
	for _, password := range invalid {
		if err := ValidatePassword(password); err == nil {
			t.Errorf("ValidatePassword(%q) returned no error", password)
		}
	}
}
