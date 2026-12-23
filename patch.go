package acp

import (
	"bytes"
	"encoding/json"
)

// Patch is a field of an update to something the client already holds. The zero
// Patch is left off the wire and changes nothing, Set replaces the stored value,
// and Clear, null on the wire, removes it.
type Patch[T any] struct {
	Value *T
	Clear bool
}

// Set makes a Patch that replaces the stored value with v.
func Set[T any](v T) Patch[T] { return Patch[T]{Value: &v} }

// Clear makes a Patch that removes the stored value.
func Clear[T any]() Patch[T] { return Patch[T]{Clear: true} }

func (p Patch[T]) MarshalJSON() ([]byte, error) { return json.Marshal(p.Value) }

func (p *Patch[T]) UnmarshalJSON(data []byte) error {
	*p = Patch[T]{}
	if bytes.Equal(data, []byte("null")) {
		p.Clear = true
		return nil
	}
	return json.Unmarshal(data, &p.Value)
}
