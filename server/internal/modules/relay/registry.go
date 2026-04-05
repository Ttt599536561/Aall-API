package relay

import "fmt"

type ProviderRegistry struct {
	adapters map[string]ProviderAdapter
}

func NewProviderRegistry() *ProviderRegistry {
	r := &ProviderRegistry{adapters: make(map[string]ProviderAdapter)}
	r.Register(&OpenAIAdapter{})
	r.Register(&AnthropicAdapter{})
	return r
}

func (r *ProviderRegistry) Register(a ProviderAdapter) {
	r.adapters[a.Name()] = a
}

func (r *ProviderRegistry) Get(name string) (ProviderAdapter, error) {
	a, ok := r.adapters[name]
	if !ok {
		return nil, fmt.Errorf("unknown provider: %s", name)
	}
	return a, nil
}
