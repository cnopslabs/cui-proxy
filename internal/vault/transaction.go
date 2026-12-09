package vault

import (
	"context"
	"fmt"

	"cui-proxy/internal/synth"
)

// Transaction stages one request's allocations and reservations alongside the
// shared vault. It belongs to a single request and must not be used concurrently.
type Transaction struct {
	base    *Vault
	pending *Vault
	version uint64
}

// Stage starts an optimistic transaction without copying the shared mappings.
func (v *Vault) Stage() *Transaction {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return &Transaction{
		base:    v,
		pending: &Vault{fwd: map[string]string{}, rev: map[string]string{}, cls: map[string]string{}, reals: map[string]struct{}{}},
		version: v.version,
	}
}

// Commit publishes the prepared mappings atomically only if the vault still
// has the state used for allocation. On conflict, the caller must prepare
// again and obtain approval for any changed request before publishing state.
// Discarding a transaction requires no cleanup of the shared vault.
func (t *Transaction) Commit(ctx context.Context) bool {
	v := t.base
	v.mu.Lock()
	defer v.mu.Unlock()
	if ctx.Err() != nil || v.version != t.version {
		return false
	}
	if t.pending.noOverflow {
		v.disableOverflow()
	}
	for real := range t.pending.reals {
		v.reserveForm(real)
	}
	for fk, syn := range t.pending.fwd {
		v.insert(fk, t.pending.rev[syn], syn)
	}
	return true
}

func (t *Transaction) Admit(items []Item) (int, error) {
	if i, err := t.pending.Admit(items); err != nil {
		return i, err
	}
	t.base.mu.RLock()
	defer t.base.mu.RUnlock()
	for i, item := range items {
		for _, form := range forms(item.Class, item.Real) {
			if _, ok := t.base.rev[form]; ok {
				return i, ErrAmbiguous
			}
		}
	}
	return -1, nil
}

func (t *Transaction) Pseudonym(class, real string) (string, error) {
	if !synth.Known(class) {
		return "", fmt.Errorf("vault: unknown class %q", class)
	}
	fk := class + "\x00" + real
	if syn, ok := t.pending.fwd[fk]; ok {
		return syn, nil
	}
	v := t.base
	v.mu.RLock()
	defer v.mu.RUnlock()
	if syn, ok := v.fwd[fk]; ok {
		return syn, nil
	}
	t.pending.noteReal(class, real)
	syn, err := v.coin(class, real, v.noOverflow || t.pending.noOverflow, func(candidate string) bool {
		return t.pending.taken(candidate) || v.taken(candidate)
	})
	if err != nil {
		return "", err
	}
	t.pending.insert(fk, real, syn)
	return syn, nil
}

func (t *Transaction) Fingerprint(class, real string) string {
	return t.base.Fingerprint(class, real)
}

func (t *Transaction) Real(synthetic string) (string, bool) {
	if real, ok := t.pending.rev[synthetic]; ok {
		return real, true
	}
	return t.base.Real(synthetic)
}

func (t *Transaction) ClassOf(synthetic string) (string, bool) {
	if class, ok := t.pending.cls[synthetic]; ok {
		return class, true
	}
	return t.base.ClassOf(synthetic)
}

func (t *Transaction) IsSynthetic(synthetic string) bool {
	_, ok := t.Real(synthetic)
	return ok
}

func (t *Transaction) Len() int {
	return t.base.Len() + len(t.pending.fwd)
}

func (t *Transaction) Synthetics() []string {
	t.base.mu.RLock()
	out := append([]string(nil), t.base.sorted...)
	t.base.mu.RUnlock()
	out = append(out, t.pending.sorted...)
	sortSynthetics(out)
	return out
}
