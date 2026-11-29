// Copyright 2026 Cofide Limited.
// SPDX-License-Identifier: Apache-2.0

package fake

import (
	"testing"

	trustzonepb "github.com/cofide/cofide-api-sdk/gen/go/cofide/trust_zone/v1beta1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// newFake returns a FakeConnect holding the given trust zones.
func newFake(t *testing.T, trustZones ...*trustzonepb.TrustZone) *FakeConnect {
	t.Helper()
	f := New()
	for _, trustZone := range trustZones {
		require.NoError(t, f.TrustZones.Seed(trustZone.GetId(), trustZone))
	}
	return f
}

func trustZone(id, orgID, name, trustDomain string) *trustzonepb.TrustZone {
	return &trustzonepb.TrustZone{Id: id, OrgId: orgID, Name: name, TrustDomain: trustDomain}
}

func requireStatus(t *testing.T, err error, code codes.Code, message string) {
	t.Helper()
	require.Error(t, err)
	assert.Equal(t, code, status.Code(err), err.Error())
	assert.Equal(t, message, status.Convert(err).Message())
}

func TestTable_Get(t *testing.T) {
	t.Parallel()
	want := trustZone("tz-1", "org", "tz", "example.org")
	f := newFake(t, want)

	got, err := f.TrustZones.Get("tz-1")
	require.NoError(t, err)
	assert.EqualExportedValues(t, want, got)

	_, err = f.TrustZones.Get("missing")
	requireStatus(t, err, codes.NotFound, `trust zone "missing" not found`)
}

func TestTable_NoAliasing(t *testing.T) {
	t.Parallel()
	inserted := trustZone("tz-1", "org", "tz", "example.org")
	f := newFake(t, inserted)

	inserted.Name = "changed by inserter"

	got, err := f.TrustZones.Get("tz-1")
	require.NoError(t, err)
	got.Name = "changed by getter"

	for _, listed := range f.TrustZones.All() {
		listed.Name = "changed by lister"
	}

	looked, err := Lookup(f.TrustZones, TrustZoneTrustDomain, "example.org")
	require.NoError(t, err)
	looked.Name = "changed by looker"

	f.TrustZones.Snapshot()["tz-1"].Name = "changed by snapshotter"

	assert.Equal(t, "tz", f.TrustZones.Snapshot()["tz-1"].GetName())
}

func TestTable_Insert(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		trustZone   *trustzonepb.TrustZone
		wantCode    codes.Code
		wantMessage string
	}{
		{name: "new", trustZone: trustZone("tz-2", "org", "new", "new.example.org")},
		{name: "same name in other organization", trustZone: trustZone("tz-2", "other-org", "tz", "new.example.org")},
		{
			name:        "ID exists",
			trustZone:   trustZone("tz-1", "org", "new", "new.example.org"),
			wantCode:    codes.AlreadyExists,
			wantMessage: `trust zone "tz-1" already exists`,
		},
		{
			name:        "name exists in organization",
			trustZone:   trustZone("tz-2", "org", "tz", "new.example.org"),
			wantCode:    codes.AlreadyExists,
			wantMessage: `trust zone with name "tz" in organization "org" already exists`,
		},
		{
			name:        "trust domain exists",
			trustZone:   trustZone("tz-2", "other-org", "new", "example.org"),
			wantCode:    codes.AlreadyExists,
			wantMessage: `trust zone with trust domain "example.org" already exists`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFake(t, trustZone("tz-1", "org", "tz", "example.org"))

			err := f.TrustZones.Insert(tt.trustZone.GetId(), tt.trustZone)
			if tt.wantCode != codes.OK {
				requireStatus(t, err, tt.wantCode, tt.wantMessage)
				assert.Len(t, f.TrustZones.Snapshot(), 1)
				return
			}
			require.NoError(t, err)
			assert.EqualExportedValues(t, tt.trustZone, f.TrustZones.Snapshot()["tz-2"])
		})
	}
}

func TestTable_Replace(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		trustZone *trustzonepb.TrustZone
		wantCode  codes.Code
	}{
		{name: "new name", trustZone: trustZone("tz-1", "org", "new", "one.example.org")},
		{name: "own keys", trustZone: trustZone("tz-1", "org", "one", "one.example.org")},
		{name: "missing", trustZone: trustZone("missing", "org", "new", "new.example.org"), wantCode: codes.NotFound},
		{name: "name of another", trustZone: trustZone("tz-1", "org", "two", "one.example.org"), wantCode: codes.AlreadyExists},
		{name: "trust domain of another", trustZone: trustZone("tz-1", "org", "one", "two.example.org"), wantCode: codes.AlreadyExists},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			original := trustZone("tz-1", "org", "one", "one.example.org")
			f := newFake(t, original, trustZone("tz-2", "org", "two", "two.example.org"))

			err := f.TrustZones.Replace(tt.trustZone.GetId(), tt.trustZone)
			if tt.wantCode != codes.OK {
				require.Error(t, err)
				assert.Equal(t, tt.wantCode, status.Code(err), err.Error())
				assert.EqualExportedValues(t, original, f.TrustZones.Snapshot()["tz-1"])
				return
			}
			require.NoError(t, err)
			assert.EqualExportedValues(t, tt.trustZone, f.TrustZones.Snapshot()["tz-1"])
		})
	}
}

func TestTable_Put(t *testing.T) {
	t.Parallel()
	f := newFake(t, trustZone("tz-1", "org", "one", "one.example.org"))

	require.NoError(t, f.TrustZones.Put("tz-2", trustZone("tz-2", "org", "two", "two.example.org")))
	require.NoError(t, f.TrustZones.Put("tz-2", trustZone("tz-2", "org", "new", "two.example.org")))
	assert.Equal(t, "new", f.TrustZones.Snapshot()["tz-2"].GetName())

	err := f.TrustZones.Put("tz-2", trustZone("tz-2", "org", "one", "two.example.org"))
	assert.Equal(t, codes.AlreadyExists, status.Code(err))
}

func TestTable_Delete(t *testing.T) {
	t.Parallel()
	f := newFake(t, trustZone("tz-1", "org", "tz", "example.org"))

	require.NoError(t, f.TrustZones.Delete("tz-1"))
	assert.False(t, f.TrustZones.Exists("tz-1"))
	requireStatus(t, f.TrustZones.Delete("tz-1"), codes.NotFound, `trust zone "tz-1" not found`)
}

func TestTable_DeleteIfExists(t *testing.T) {
	t.Parallel()
	f := newFake(t, trustZone("tz-1", "org", "tz", "example.org"))

	f.TrustZones.DeleteIfExists("tz-1")
	assert.Empty(t, f.TrustZones.Snapshot())
	f.TrustZones.DeleteIfExists("tz-1")
}

func TestTable_All(t *testing.T) {
	t.Parallel()
	f := newFake(t,
		trustZone("c", "org", "c", "c.example.org"),
		trustZone("a", "org", "a", "a.example.org"),
		trustZone("b", "org", "b", "b.example.org"),
	)

	// Run repeatedly, since an unsorted implementation could pass by chance.
	for range 20 {
		var ids []string
		for id := range f.TrustZones.All() {
			ids = append(ids, id)
		}
		require.Equal(t, []string{"a", "b", "c"}, ids)
	}

	var ids []string
	for id := range f.TrustZones.All() {
		ids = append(ids, id)
		if len(ids) == 2 {
			break
		}
	}
	assert.Equal(t, []string{"a", "b"}, ids)
}

func TestLookup(t *testing.T) {
	t.Parallel()
	want := trustZone("tz-1", "org", "tz", "example.org")
	f := newFake(t, want, trustZone("tz-2", "other-org", "tz", "other.example.org"))

	got, err := Lookup(f.TrustZones, TrustZoneName, OrgName{OrgID: "org", Name: "tz"})
	require.NoError(t, err)
	assert.EqualExportedValues(t, want, got)

	got, err = Lookup(f.TrustZones, TrustZoneTrustDomain, "example.org")
	require.NoError(t, err)
	assert.EqualExportedValues(t, want, got)

	_, err = Lookup(f.TrustZones, TrustZoneName, OrgName{OrgID: "missing", Name: "tz"})
	requireStatus(t, err, codes.NotFound, `trust zone with name "tz" in organization "missing" not found`)
}

func TestTable_SeedAndSnapshotLock(t *testing.T) {
	t.Parallel()
	f := newFake(t)

	// Seed and Snapshot take the lock themselves, so they are safe to call while fakes run in other goroutines.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 100 {
			f.Mu.Lock()
			f.TrustZones.DeleteIfExists("tz-1")
			f.Mu.Unlock()
		}
	}()
	for range 100 {
		_ = f.TrustZones.Seed("tz-1", trustZone("tz-1", "org", "tz", "example.org"))
		_ = f.TrustZones.Snapshot()
	}
	<-done
}
