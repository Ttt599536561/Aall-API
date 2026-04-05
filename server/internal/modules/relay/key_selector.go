package relay

import (
	"encoding/json"
	"fmt"
	"sync"

	"github.com/example/aall-api/server/internal/model"
	"github.com/example/aall-api/server/internal/security"
)

// KeyResolver selects an API key from a channel's encrypted key pool.
type KeyResolver interface {
	SelectKey(ch model.Channel) (string, error)
}

// KeySelector decrypts channel API keys and round-robins among them.
type KeySelector struct {
	encryptionKey []byte
	mu            sync.Mutex
	counters      map[uint]int // channelID → current index
}

const maxKeySelectorEntries = 200

func NewKeySelector(encryptionKey []byte) *KeySelector {
	return &KeySelector{
		encryptionKey: encryptionKey,
		counters:      make(map[uint]int),
	}
}

// SelectKey decrypts the channel's API keys and returns the next key in round-robin order.
func (s *KeySelector) SelectKey(ch model.Channel) (string, error) {
	if ch.APIKeys == "" {
		return "", fmt.Errorf("channel configuration error: no API keys configured")
	}

	keys, err := s.decryptKeys(ch.APIKeys)
	if err != nil {
		return "", fmt.Errorf("channel configuration error: unable to read API keys")
	}

	if len(keys) == 0 {
		return "", fmt.Errorf("channel configuration error: no API keys configured")
	}

	if len(keys) == 1 {
		return keys[0], nil
	}

	s.mu.Lock()
	idx := s.counters[ch.ID] % len(keys)
	s.counters[ch.ID] = idx + 1
	// Eviction
	if len(s.counters) > maxKeySelectorEntries {
		s.evictOne(ch.ID)
	}
	s.mu.Unlock()

	return keys[idx], nil
}

func (s *KeySelector) decryptKeys(encrypted string) ([]string, error) {
	decrypted, err := security.DecryptString(encrypted, s.encryptionKey)
	if err != nil {
		return nil, err
	}
	var keys []string
	if err := json.Unmarshal([]byte(decrypted), &keys); err != nil {
		return nil, err
	}
	return keys, nil
}

// evictOne removes an arbitrary entry that isn't the current channel.
func (s *KeySelector) evictOne(keep uint) {
	for id := range s.counters {
		if id != keep {
			delete(s.counters, id)
			return
		}
	}
}
