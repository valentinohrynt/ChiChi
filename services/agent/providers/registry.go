package providers

import (
	"errors"
	"fmt"
	"sort"
	"sync"
)

// Factory constructs a provider from validated configuration.
type Factory func(Config) (Provider, error)

var defaultFactories = map[Type]Factory{
	TypeOpenAI:           NewOpenAI,
	TypeOpenRouter:       NewOpenAI,
	TypeOllama:           NewOpenAI,
	TypeOpenAICompatible: NewOpenAI,
	TypeGemini:           NewGemini,
}

// NewProvider constructs one of the built-in provider adapters.
func NewProvider(cfg Config) (Provider, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	factory, ok := defaultFactories[cfg.Type]
	if !ok {
		return nil, fmt.Errorf("unsupported provider type %q", cfg.Type)
	}
	return factory(cfg)
}

// Registry holds configured providers by ID. Configurations are validated
// before insertion and can be swapped atomically during reload.
type Registry struct {
	mu        sync.RWMutex
	factories map[Type]Factory
	providers map[string]Provider
}

func NewRegistry() *Registry {
	r := &Registry{factories: map[Type]Factory{}, providers: map[string]Provider{}}
	for typ, factory := range defaultFactories {
		r.factories[typ] = factory
	}
	return r
}

func (r *Registry) RegisterFactory(typ Type, factory Factory) error {
	if typ == "" || factory == nil {
		return errors.New("invalid provider factory")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.factories[typ] = factory
	return nil
}

// Register validates and adds a provider, replacing the same ID atomically.
func (r *Registry) Register(cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	r.mu.Lock()
	factory, ok := r.factories[cfg.Type]
	if !ok {
		r.mu.Unlock()
		return fmt.Errorf("unsupported provider type %q", cfg.Type)
	}
	r.mu.Unlock()
	provider, err := factory(cfg)
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.providers[cfg.ID] = provider
	r.mu.Unlock()
	return nil
}

// Resolve returns a provider by ID and implements ProviderLookup.
func (r *Registry) Resolve(id string) (Provider, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	provider, ok := r.providers[id]
	if !ok {
		return nil, fmt.Errorf("provider %q not found", id)
	}
	return provider, nil
}

func (r *Registry) Remove(id string) {
	r.mu.Lock()
	delete(r.providers, id)
	r.mu.Unlock()
}

// List returns redacted provider configurations ordered by ID.
func (r *Registry) List() []Config {
	r.mu.RLock()
	out := make([]Config, 0, len(r.providers))
	for _, provider := range r.providers {
		cfg := provider.Config().Public()
		if revision := provider.Config().Revision; revision != "" {
			cfg.Revision = revision
		}
		out = append(out, cfg)
	}
	r.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
