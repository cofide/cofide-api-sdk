// Copyright 2026 Cofide Limited.
// SPDX-License-Identifier: Apache-2.0

package fake

import (
	trustbundlepb "github.com/cofide/cofide-api-sdk/gen/go/cofide/common/trust_bundle/v1beta1"
	trustzonepb "github.com/cofide/cofide-api-sdk/gen/go/cofide/trust_zone/v1beta1"
	agentpb "github.com/cofide/cofide-api-sdk/gen/go/proto/agent/v1alpha1"
	"github.com/cofide/cofide-api-sdk/pkg/connect/fake/fieldbehavior"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// The methods in this file are the fake's equivalent of Connect's app layer for trust zones. The fake servers for
// each API version translate their requests to these methods, and keep only the rules of their own version.
//
// Each method holds Mu for the whole of its operation, so a server must not hold it when calling one.

// CreateTrustZone stores a copy of trustZone with a new ID, and returns it.
//
// Like Connect, whichever API version is used, it ignores the values of output-only fields, requires the required
// fields, requires the trust zone's organization to exist, and sets the creation time.
func (f *FakeConnect) CreateTrustZone(trustZone *trustzonepb.TrustZone) (*trustzonepb.TrustZone, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()

	if trustZone == nil {
		return nil, errNoTrustZone
	}
	trustZone = proto.CloneOf(trustZone)
	fieldbehavior.ClearOutputOnly(trustZone)
	if err := fieldbehavior.CheckRequired(trustZone); err != nil {
		return nil, err
	}
	if _, ok := f.Organizations[trustZone.GetOrgId()]; !ok {
		return nil, status.Error(codes.InvalidArgument, "organization not found")
	}

	trustZone.Id = uuid.New().String()
	trustZone.CreatedAt = timestamppb.Now()
	if err := f.TrustZones.Insert(trustZone.GetId(), trustZone); err != nil {
		return nil, err
	}
	return trustZone, nil
}

// errNoTrustZone is returned for a create or update without a trust zone, which an API version whose request
// annotations don't require one can pass.
var errNoTrustZone = status.Error(codes.InvalidArgument, "trust zone is required")

// errNoBundle is returned for a registration or bundle update without a bundle.
var errNoBundle = status.Error(codes.InvalidArgument, "bundle must be provided")

// GetTrustZone returns the trust zone with the given ID.
func (f *FakeConnect) GetTrustZone(trustZoneID string) (*trustzonepb.TrustZone, error) {
	f.Mu.RLock()
	defer f.Mu.RUnlock()

	return f.TrustZones.Get(trustZoneID)
}

// GetTrustZoneByName returns the trust zone with the given name in an organization.
func (f *FakeConnect) GetTrustZoneByName(orgID, name string) (*trustzonepb.TrustZone, error) {
	f.Mu.RLock()
	defer f.Mu.RUnlock()

	return Lookup(f.TrustZones, TrustZoneName, OrgName{OrgID: orgID, Name: name})
}

// GetTrustZoneByTrustDomain returns the trust zone with the given trust domain.
func (f *FakeConnect) GetTrustZoneByTrustDomain(trustDomain string) (*trustzonepb.TrustZone, error) {
	f.Mu.RLock()
	defer f.Mu.RUnlock()

	return Lookup(f.TrustZones, TrustZoneTrustDomain, trustDomain)
}

// ListTrustZones returns the trust zones for which match returns true, in ascending ID order.
func (f *FakeConnect) ListTrustZones(match func(*trustzonepb.TrustZone) bool) []*trustzonepb.TrustZone {
	f.Mu.RLock()
	defer f.Mu.RUnlock()

	trustZones := []*trustzonepb.TrustZone{}
	for _, trustZone := range f.TrustZones.All() {
		if match(trustZone) {
			trustZones = append(trustZones, trustZone)
		}
	}
	return trustZones
}

// UpdateTrustZone updates the trust zone with the given ID from update, and returns it.
//
// mask selects the fields to update, as fieldbehavior.ApplyUpdate describes: nil updates every updatable field, and a
// mask selecting nothing changes nothing, not even the last updated time. Like Connect, whichever API version is used,
// the updated trust zone must have its required fields.
func (f *FakeConnect) UpdateTrustZone(trustZoneID string, update *trustzonepb.TrustZone, mask proto.Message) (*trustzonepb.TrustZone, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()

	if update == nil {
		return nil, errNoTrustZone
	}
	stored, err := f.TrustZones.Get(trustZoneID)
	if err != nil {
		return nil, err
	}
	changed, err := fieldbehavior.ApplyUpdate(stored, update, mask)
	if err != nil {
		return nil, err
	}
	if !changed {
		return stored, nil
	}
	if err := fieldbehavior.CheckRequired(stored); err != nil {
		return nil, err
	}
	stored.LastUpdatedAt = timestamppb.Now()
	if err := f.TrustZones.Replace(trustZoneID, stored); err != nil {
		return nil, err
	}
	return stored, nil
}

// DeleteTrustZone deletes the trust zone with the given ID, or returns a NotFound error. Like Connect's database, it
// also deletes the trust zone's bundle and join tokens.
func (f *FakeConnect) DeleteTrustZone(trustZoneID string) error {
	f.Mu.Lock()
	defer f.Mu.Unlock()

	if err := f.TrustZones.Delete(trustZoneID); err != nil {
		return err
	}
	f.TrustZoneBundles.DeleteIfExists(trustZoneID)
	delete(f.AgentJoinTokens, trustZoneID)
	return nil
}

// PublishTrustZoneBundle stores bundle as the bundle of the trust zone identified by its trust domain.
func (f *FakeConnect) PublishTrustZoneBundle(bundle *trustbundlepb.Bundle) error {
	f.Mu.Lock()
	defer f.Mu.Unlock()

	trustZone, err := f.trustZoneForBundle(bundle)
	if err != nil {
		return err
	}
	return f.TrustZoneBundles.Put(trustZone.GetId(), bundle)
}

// RegisterTrustZoneBundle stores bundle as the bundle of the trust zone identified by its trust domain, for a
// registration authenticated by joinToken. A join token must be one issued for the trust zone, and is single use, so
// a successful registration removes it. An empty joinToken means the caller has authenticated the registration some
// other way.
func (f *FakeConnect) RegisterTrustZoneBundle(bundle *trustbundlepb.Bundle, joinToken string) error {
	f.Mu.Lock()
	defer f.Mu.Unlock()

	trustZone, err := f.trustZoneForBundle(bundle)
	if err != nil {
		return err
	}
	if joinToken != "" {
		if err := f.consumeJoinToken(trustZone.GetId(), joinToken); err != nil {
			return err
		}
	}
	return f.TrustZoneBundles.Put(trustZone.GetId(), bundle)
}

// RegisterAgent creates an agent for a cluster in a trust zone, stores bundle as the trust zone's bundle, and returns
// the agent's ID. The registration is authenticated by joinToken, which is checked and used up as
// RegisterTrustZoneBundle describes.
func (f *FakeConnect) RegisterAgent(trustZoneID, clusterID, joinToken string, bundle *trustbundlepb.Bundle) (string, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()

	if bundle == nil {
		return "", errNoBundle
	}
	if err := f.ValidateTrustZone(trustZoneID); err != nil {
		return "", err
	}
	if err := f.ValidateCluster(clusterID); err != nil {
		return "", err
	}
	if joinToken == "" {
		return "", status.Error(codes.InvalidArgument, "join token must be non-empty")
	}
	if err := f.consumeJoinToken(trustZoneID, joinToken); err != nil {
		return "", err
	}
	if err := f.TrustZoneBundles.Put(trustZoneID, bundle); err != nil {
		return "", err
	}
	id := uuid.New().String()
	f.Agents[id] = &agentpb.Agent{Id: &id, ClusterId: &clusterID, TrustZoneId: &trustZoneID}
	return id, nil
}

// RegisterTrustZoneServerBundle stores bundle as the bundle of a trust zone server's trust zone. The server is
// identified by its ID if trustZoneServerID is not empty, or otherwise by the cluster it runs in.
func (f *FakeConnect) RegisterTrustZoneServerBundle(trustZoneServerID, clusterID string, bundle *trustbundlepb.Bundle) error {
	f.Mu.Lock()
	defer f.Mu.Unlock()

	if bundle == nil {
		return errNoBundle
	}
	var trustZoneID string
	if trustZoneServerID != "" {
		trustZoneServer, ok := f.TrustZoneServers[trustZoneServerID]
		if !ok {
			return status.Error(codes.InvalidArgument, "invalid trust zone server ID")
		}
		trustZoneID = trustZoneServer.GetTrustZoneId()
	} else {
		cluster, ok := f.Clusters[clusterID]
		if !ok {
			return status.Error(codes.InvalidArgument, "invalid cluster")
		}
		trustZoneID = cluster.GetTrustZoneId()
	}
	if err := f.ValidateTrustZone(trustZoneID); err != nil {
		return err
	}
	return f.TrustZoneBundles.Put(trustZoneID, bundle)
}

// UpdateTrustZoneBundle merges bundle into the bundle of the trust zone with the given ID, or stores it if the trust
// zone has none. Authorities replace the stored ones only if bundle has some.
func (f *FakeConnect) UpdateTrustZoneBundle(trustZoneID string, bundle *trustbundlepb.Bundle) error {
	f.Mu.Lock()
	defer f.Mu.Unlock()

	if bundle == nil {
		return errNoBundle
	}
	if err := f.ValidateTrustZone(trustZoneID); err != nil {
		return err
	}
	existing, err := f.TrustZoneBundles.Get(trustZoneID)
	if err != nil {
		return f.TrustZoneBundles.Put(trustZoneID, bundle)
	}
	if bundle.GetTrustDomain() != existing.GetTrustDomain() {
		return status.Error(codes.InvalidArgument, "incorrect trust domain")
	}
	if bundle.X509Authorities != nil {
		existing.X509Authorities = bundle.X509Authorities
	}
	if bundle.JwtAuthorities != nil {
		existing.JwtAuthorities = bundle.JwtAuthorities
	}
	existing.RefreshHint = bundle.GetRefreshHint()
	existing.SequenceNumber = bundle.GetSequenceNumber()
	return f.TrustZoneBundles.Put(trustZoneID, existing)
}

// trustZoneForBundle returns the trust zone identified by the bundle's trust domain.
func (f *FakeConnect) trustZoneForBundle(bundle *trustbundlepb.Bundle) (*trustzonepb.TrustZone, error) {
	if bundle == nil {
		return nil, errNoBundle
	}
	trustZone, err := Lookup(f.TrustZones, TrustZoneTrustDomain, bundle.GetTrustDomain())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "no trust zone for bundle trust domain")
	}
	return trustZone, nil
}

// consumeJoinToken checks that joinToken was issued for the trust zone, and removes it, since a join token is single use.
func (f *FakeConnect) consumeJoinToken(trustZoneID, joinToken string) error {
	tokens := f.AgentJoinTokens[trustZoneID]
	clusterID, ok := tokenKey(tokens, joinToken)
	if !ok {
		return status.Error(codes.Unauthenticated, "invalid join token")
	}
	delete(tokens, clusterID)
	return nil
}

// tokenKey returns the cluster ID a join token was issued for, from a trust zone's join tokens keyed by cluster ID.
func tokenKey(tokens map[string]string, token string) (string, bool) {
	for clusterID, t := range tokens {
		if t == token {
			return clusterID, true
		}
	}
	return "", false
}
