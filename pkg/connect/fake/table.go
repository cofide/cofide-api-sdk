// Copyright 2026 Cofide Limited.
// SPDX-License-Identifier: Apache-2.0

package fake

import (
	"fmt"
	"iter"
	"maps"
	"slices"
	"strconv"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// Table holds one kind of resource in a FakeConnect, keyed by ID.
//
// It stores and returns copies, so a caller can never alias the stored
// resources, and reports missing and duplicate resources with the gRPC
// statuses Connect uses. It checks a resource's unique keys on every write.
//
// Its methods, but for Seed and Snapshot, do no locking of their own:
// FakeConnect.Mu guards a table as it does the maps, so that an operation can
// change several tables atomically.
type Table[T proto.Message] struct {
	mu       *sync.RWMutex
	resource string
	keys     []uniqueKey[T]
	rows     map[string]T
}

// newTable returns an empty table guarded by mu, of resources named resource,
// such as "trust zone", in its error messages. No two resources may share a
// value of any of keys.
func newTable[T proto.Message](mu *sync.RWMutex, resource string, keys ...uniqueKey[T]) *Table[T] {
	return &Table[T]{
		mu:       mu,
		resource: resource,
		keys:     keys,
		rows:     make(map[string]T),
	}
}

// Get returns a copy of the resource with the given ID, or a NotFound error.
func (t *Table[T]) Get(id string) (T, error) {
	row, ok := t.rows[id]
	if !ok {
		var zero T
		return zero, t.notFound(id)
	}
	return proto.CloneOf(row), nil
}

// Exists reports whether there is a resource with the given ID.
func (t *Table[T]) Exists(id string) bool {
	_, ok := t.rows[id]
	return ok
}

// All returns an iterator over the IDs and copies of the resources, in
// ascending ID order, so that fake List methods are deterministic.
func (t *Table[T]) All() iter.Seq2[string, T] {
	return func(yield func(string, T) bool) {
		for _, id := range slices.Sorted(maps.Keys(t.rows)) {
			if !yield(id, proto.CloneOf(t.rows[id])) {
				return
			}
		}
	}
}

// Insert stores a copy of row with the given ID. It returns an AlreadyExists
// error if there is already a resource with that ID, or one sharing a unique
// key with row.
func (t *Table[T]) Insert(id string, row T) error {
	if t.Exists(id) {
		return status.Errorf(codes.AlreadyExists, "%s %q already exists", t.resource, id)
	}
	return t.Put(id, row)
}

// Replace replaces the resource with the given ID by a copy of row. It returns
// a NotFound error if there is no resource with that ID, or an AlreadyExists
// error if another resource shares a unique key with row.
func (t *Table[T]) Replace(id string, row T) error {
	if !t.Exists(id) {
		return t.notFound(id)
	}
	return t.Put(id, row)
}

// Put stores a copy of row with the given ID, whether or not there is already
// a resource with that ID. It returns an AlreadyExists error if another
// resource shares a unique key with row.
func (t *Table[T]) Put(id string, row T) error {
	for _, key := range t.keys {
		for otherID, other := range t.rows {
			if otherID != id && key.conflicts(row, other) {
				return status.Errorf(codes.AlreadyExists, "%s with %s already exists", t.resource, key.describeRow(row))
			}
		}
	}
	t.rows[id] = proto.CloneOf(row)
	return nil
}

// Delete deletes the resource with the given ID, or returns a NotFound error.
func (t *Table[T]) Delete(id string) error {
	if !t.Exists(id) {
		return t.notFound(id)
	}
	delete(t.rows, id)
	return nil
}

// DeleteIfExists deletes the resource with the given ID, if there is one.
func (t *Table[T]) DeleteIfExists(id string) {
	delete(t.rows, id)
}

// Seed inserts a copy of row with the given ID, as Insert does, holding the
// table's lock. It is for setting up tests, so must not be called with the
// lock held.
func (t *Table[T]) Seed(id string, row T) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.Insert(id, row)
}

// Snapshot returns copies of the resources, keyed by ID, holding the table's
// lock. It is for inspecting state in tests, so must not be called with the
// lock held.
func (t *Table[T]) Snapshot() map[string]T {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return maps.Collect(t.All())
}

// Lookup returns a copy of the resource in table whose value of key is value,
// or a NotFound error.
//
// It would be a method of Table, but a method cannot have type parameters of
// its own before Go 1.27, and this module supports Go 1.26. Make it one once
// the module requires Go 1.27.
func Lookup[T proto.Message, K comparable](table *Table[T], key *Key[T, K], value K) (T, error) {
	for _, id := range slices.Sorted(maps.Keys(table.rows)) {
		if row := table.rows[id]; key.of(row) == value {
			return proto.CloneOf(row), nil
		}
	}
	var zero T
	return zero, status.Errorf(codes.NotFound, "%s with %s not found", table.resource, key.describe(value))
}

func (t *Table[T]) notFound(id string) error {
	return status.Errorf(codes.NotFound, "%s %q not found", t.resource, id)
}

type uniqueKey[T proto.Message] interface {
	conflicts(a, b T) bool
	describeRow(row T) string
}

// Key is a unique key of the resources in a Table, other than their ID, such
// as a trust zone's trust domain.
type Key[T proto.Message, K comparable] struct {
	desc string
	of   func(T) K
}

// NewKey returns a unique key whose value for a resource is of(resource).
// desc names it in error messages, such as "trust domain". A value that is a
// fmt.Stringer describes itself in them, so its String method can add to desc.
func NewKey[T proto.Message, K comparable](desc string, of func(T) K) *Key[T, K] {
	return &Key[T, K]{desc: desc, of: of}
}

func (k *Key[T, K]) conflicts(a, b T) bool {
	return k.of(a) == k.of(b)
}

func (k *Key[T, K]) describeRow(row T) string {
	return k.describe(k.of(row))
}

func (k *Key[T, K]) describe(value K) string {
	switch value := any(value).(type) {
	case fmt.Stringer:
		return k.desc + " " + value.String()
	case string:
		return k.desc + " " + strconv.Quote(value)
	default:
		return fmt.Sprintf("%s %v", k.desc, value)
	}
}
