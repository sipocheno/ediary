package providers

import (
	"fmt"
	"strings"
)

// Registry holds all registered e-diary providers (both active and coming_soon placeholders).
type Registry struct {
	order []string
	items map[string]Provider
}

// NewRegistry creates an empty provider registry.
func NewRegistry() *Registry {
	return &Registry{
		items: make(map[string]Provider),
	}
}

// NewDefaultRegistry returns the standard registry with SPB, MES, and beta portals
// (Dnevnik.ru, ElJur, NetCity).
func NewDefaultRegistry() *Registry {
	r := NewRegistry()
	r.Register(NewSPBProvider(""))
	r.Register(NewMESProvider(""))
	r.Register(NewDnevnikRUProvider(""))
	r.Register(NewEljurProvider(""))
	r.Register(NewNetCityProvider(""))
	return r
}

// Register adds or replaces a provider implementation in insertion order.
func (r *Registry) Register(p Provider) {
	if p == nil {
		return
	}
	id := strings.ToLower(strings.TrimSpace(p.Descriptor().ID))
	if id == "" {
		return
	}
	if _, exists := r.items[id]; !exists {
		r.order = append(r.order, id)
	}
	r.items[id] = p
}

// Get retrieves a provider by ID (case-insensitive).
func (r *Registry) Get(id string) (Provider, error) {
	if r == nil {
		return nil, fmt.Errorf("provider registry is nil")
	}
	p, ok := r.items[strings.ToLower(strings.TrimSpace(id))]
	if !ok {
		return nil, fmt.Errorf("unknown provider %q", id)
	}
	return p, nil
}

// Descriptors returns metadata for all registered providers in display order.
func (r *Registry) Descriptors() []ProviderDescriptor {
	if r == nil {
		return nil
	}
	out := make([]ProviderDescriptor, 0, len(r.order))
	for _, id := range r.order {
		if p, ok := r.items[id]; ok {
			out = append(out, p.Descriptor())
		}
	}
	return out
}
