package relay

import "gorm.io/gorm"

// NewService creates a fully wired RelayExecutor with all dependencies.
func NewService(db *gorm.DB, encryptionKey []byte) *RelayExecutor {
	router := NewModelRouter(db)
	selector := NewChannelSelector()
	sender := NewHTTPSender()
	registry := NewProviderRegistry()
	keySelector := NewKeySelector(encryptionKey)
	return NewRelayExecutor(router, selector, sender, registry, keySelector)
}
