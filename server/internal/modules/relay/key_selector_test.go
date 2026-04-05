package relay

import (
	"crypto/rand"
	"encoding/json"
	"testing"

	"github.com/example/aall-api/server/internal/model"
	"github.com/example/aall-api/server/internal/security"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testEncKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, 32)
	_, err := rand.Read(key)
	require.NoError(t, err)
	return key
}

func encryptTestKeys(t *testing.T, keys []string, encKey []byte) string {
	t.Helper()
	data, err := json.Marshal(keys)
	require.NoError(t, err)
	encrypted, err := security.EncryptString(string(data), encKey)
	require.NoError(t, err)
	return encrypted
}

// ---------------------------------------------------------------------------
// KeySelector interface — mock for executor tests
// ---------------------------------------------------------------------------

// Verify mockKeyResolver satisfies KeyResolver interface at compile time.
// This mock is used in executor tests that don't need real encryption.
type mockKeyResolver struct {
	keys map[uint][]string // channelID → keys
	idx  map[uint]int
}

func newMockKeyResolver() *mockKeyResolver {
	return &mockKeyResolver{
		keys: make(map[uint][]string),
		idx:  make(map[uint]int),
	}
}

func (m *mockKeyResolver) SelectKey(ch model.Channel) (string, error) {
	keys, ok := m.keys[ch.ID]
	if !ok || len(keys) == 0 {
		return ch.APIKeys, nil // fallback for backward compat in tests
	}
	idx := m.idx[ch.ID] % len(keys)
	m.idx[ch.ID] = idx + 1
	return keys[idx], nil
}

// ---------------------------------------------------------------------------
// SelectKey — single key
// ---------------------------------------------------------------------------

func TestKeySelector_SingleKey(t *testing.T) {
	encKey := testEncKey(t)
	selector := NewKeySelector(encKey)

	ch := model.Channel{
		APIKeys: encryptTestKeys(t, []string{"sk-only-key"}, encKey),
	}
	ch.ID = 1

	key, err := selector.SelectKey(ch)
	require.NoError(t, err)
	assert.Equal(t, "sk-only-key", key)
}

// ---------------------------------------------------------------------------
// SelectKey — round robin across multiple keys
// ---------------------------------------------------------------------------

func TestKeySelector_RoundRobin(t *testing.T) {
	encKey := testEncKey(t)
	selector := NewKeySelector(encKey)

	ch := model.Channel{
		APIKeys: encryptTestKeys(t, []string{"key-a", "key-b", "key-c"}, encKey),
	}
	ch.ID = 1

	keys := make([]string, 6)
	for i := 0; i < 6; i++ {
		k, err := selector.SelectKey(ch)
		require.NoError(t, err)
		keys[i] = k
	}

	// Should cycle: a, b, c, a, b, c
	assert.Equal(t, "key-a", keys[0])
	assert.Equal(t, "key-b", keys[1])
	assert.Equal(t, "key-c", keys[2])
	assert.Equal(t, "key-a", keys[3])
	assert.Equal(t, "key-b", keys[4])
	assert.Equal(t, "key-c", keys[5])
}

// ---------------------------------------------------------------------------
// SelectKey — different channels have independent counters
// ---------------------------------------------------------------------------

func TestKeySelector_IndependentCounters(t *testing.T) {
	encKey := testEncKey(t)
	selector := NewKeySelector(encKey)

	ch1 := model.Channel{
		APIKeys: encryptTestKeys(t, []string{"ch1-a", "ch1-b"}, encKey),
	}
	ch1.ID = 1

	ch2 := model.Channel{
		APIKeys: encryptTestKeys(t, []string{"ch2-x", "ch2-y"}, encKey),
	}
	ch2.ID = 2

	k1, err := selector.SelectKey(ch1)
	require.NoError(t, err)
	assert.Equal(t, "ch1-a", k1)

	k2, err := selector.SelectKey(ch2)
	require.NoError(t, err)
	assert.Equal(t, "ch2-x", k2)

	k1b, err := selector.SelectKey(ch1)
	require.NoError(t, err)
	assert.Equal(t, "ch1-b", k1b)

	k2b, err := selector.SelectKey(ch2)
	require.NoError(t, err)
	assert.Equal(t, "ch2-y", k2b)
}

// ---------------------------------------------------------------------------
// SelectKey — decryption failure
// ---------------------------------------------------------------------------

func TestKeySelector_DecryptionFailure(t *testing.T) {
	encKey := testEncKey(t)
	wrongKey := testEncKey(t) // different key
	selector := NewKeySelector(wrongKey)

	ch := model.Channel{
		APIKeys: encryptTestKeys(t, []string{"sk-secret"}, encKey), // encrypted with different key
	}
	ch.ID = 1

	_, err := selector.SelectKey(ch)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "channel configuration error")
	// Should NOT leak crypto details
	assert.NotContains(t, err.Error(), "cipher")
	assert.NotContains(t, err.Error(), "authentication")
}

// ---------------------------------------------------------------------------
// SelectKey — empty keys
// ---------------------------------------------------------------------------

func TestKeySelector_EmptyKeys(t *testing.T) {
	encKey := testEncKey(t)
	selector := NewKeySelector(encKey)

	ch := model.Channel{
		APIKeys: encryptTestKeys(t, []string{}, encKey),
	}
	ch.ID = 1

	_, err := selector.SelectKey(ch)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no API keys")
}

// ---------------------------------------------------------------------------
// SelectKey — empty/unencrypted APIKeys field
// ---------------------------------------------------------------------------

func TestKeySelector_EmptyAPIKeysField(t *testing.T) {
	encKey := testEncKey(t)
	selector := NewKeySelector(encKey)

	ch := model.Channel{
		APIKeys: "",
	}
	ch.ID = 1

	_, err := selector.SelectKey(ch)
	require.Error(t, err)
}
