package security

import (
	"crypto/rand"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// Encrypt / Decrypt round-trip
// ---------------------------------------------------------------------------

func TestEncryptDecrypt_RoundTrip(t *testing.T) {
	key := make([]byte, 32)
	_, err := rand.Read(key)
	require.NoError(t, err)

	plaintext := []byte("hello, world!")
	ciphertext, err := Encrypt(plaintext, key)
	require.NoError(t, err)
	assert.NotEqual(t, plaintext, ciphertext)

	decrypted, err := Decrypt(ciphertext, key)
	require.NoError(t, err)
	assert.Equal(t, plaintext, decrypted)
}

func TestEncryptDecrypt_EmptyPlaintext(t *testing.T) {
	key := make([]byte, 32)
	_, _ = rand.Read(key)

	ciphertext, err := Encrypt([]byte(""), key)
	require.NoError(t, err)

	decrypted, err := Decrypt(ciphertext, key)
	require.NoError(t, err)
	assert.Empty(t, decrypted)
}

func TestEncryptDecrypt_LargePayload(t *testing.T) {
	key := make([]byte, 32)
	_, _ = rand.Read(key)

	// Simulate a JSON array of 50 API keys
	plaintext := make([]byte, 5000)
	for i := range plaintext {
		plaintext[i] = byte('a' + (i % 26))
	}

	ciphertext, err := Encrypt(plaintext, key)
	require.NoError(t, err)

	decrypted, err := Decrypt(ciphertext, key)
	require.NoError(t, err)
	assert.Equal(t, plaintext, decrypted)
}

// ---------------------------------------------------------------------------
// Encrypt produces different ciphertext each time (random nonce)
// ---------------------------------------------------------------------------

func TestEncrypt_DifferentCiphertextEachTime(t *testing.T) {
	key := make([]byte, 32)
	_, _ = rand.Read(key)

	plaintext := []byte("same input")
	ct1, err := Encrypt(plaintext, key)
	require.NoError(t, err)

	ct2, err := Encrypt(plaintext, key)
	require.NoError(t, err)

	assert.NotEqual(t, ct1, ct2, "two encryptions of same plaintext should produce different ciphertext")
}

// ---------------------------------------------------------------------------
// Decrypt with wrong key fails
// ---------------------------------------------------------------------------

func TestDecrypt_WrongKey(t *testing.T) {
	key1 := make([]byte, 32)
	key2 := make([]byte, 32)
	_, _ = rand.Read(key1)
	_, _ = rand.Read(key2)

	ciphertext, err := Encrypt([]byte("secret"), key1)
	require.NoError(t, err)

	_, err = Decrypt(ciphertext, key2)
	require.Error(t, err)
}

// ---------------------------------------------------------------------------
// Decrypt with corrupted ciphertext fails
// ---------------------------------------------------------------------------

func TestDecrypt_CorruptedCiphertext(t *testing.T) {
	key := make([]byte, 32)
	_, _ = rand.Read(key)

	ciphertext, err := Encrypt([]byte("secret"), key)
	require.NoError(t, err)

	// Corrupt the ciphertext
	ciphertext[len(ciphertext)-1] ^= 0xff

	_, err = Decrypt(ciphertext, key)
	require.Error(t, err)
}

// ---------------------------------------------------------------------------
// Decrypt with too-short ciphertext fails
// ---------------------------------------------------------------------------

func TestDecrypt_TooShortCiphertext(t *testing.T) {
	key := make([]byte, 32)
	_, _ = rand.Read(key)

	_, err := Decrypt([]byte("short"), key)
	require.Error(t, err)
}

// ---------------------------------------------------------------------------
// Invalid key length
// ---------------------------------------------------------------------------

func TestEncrypt_InvalidKeyLength(t *testing.T) {
	_, err := Encrypt([]byte("hello"), []byte("short-key"))
	require.Error(t, err)
}

func TestDecrypt_InvalidKeyLength(t *testing.T) {
	_, err := Decrypt([]byte("some-ciphertext-data-here-long-enough"), []byte("short-key"))
	require.Error(t, err)
}

// ---------------------------------------------------------------------------
// EncryptString / DecryptString convenience functions
// ---------------------------------------------------------------------------

func TestEncryptStringDecryptString_RoundTrip(t *testing.T) {
	key := make([]byte, 32)
	_, _ = rand.Read(key)

	original := `["sk-abc123", "sk-def456"]`
	encrypted, err := EncryptString(original, key)
	require.NoError(t, err)
	assert.NotEqual(t, original, encrypted)

	decrypted, err := DecryptString(encrypted, key)
	require.NoError(t, err)
	assert.Equal(t, original, decrypted)
}

func TestDecryptString_InvalidBase64(t *testing.T) {
	key := make([]byte, 32)
	_, _ = rand.Read(key)

	_, err := DecryptString("not-valid-base64!!!", key)
	require.Error(t, err)
}

// ---------------------------------------------------------------------------
// DeriveEncryptionKey
// ---------------------------------------------------------------------------

func TestDeriveEncryptionKey_HexInput(t *testing.T) {
	// 64 hex chars = 32 bytes
	hexKey := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	key, err := DeriveEncryptionKey(hexKey)
	require.NoError(t, err)
	assert.Len(t, key, 32)
}

func TestDeriveEncryptionKey_ShortInput_UseSHA256(t *testing.T) {
	key, err := DeriveEncryptionKey("my-secret-passphrase")
	require.NoError(t, err)
	assert.Len(t, key, 32)
}

func TestDeriveEncryptionKey_EmptyInput(t *testing.T) {
	_, err := DeriveEncryptionKey("")
	require.Error(t, err)
}

func TestDeriveEncryptionKey_ConsistentOutput(t *testing.T) {
	key1, _ := DeriveEncryptionKey("same-input")
	key2, _ := DeriveEncryptionKey("same-input")
	assert.Equal(t, key1, key2)
}
