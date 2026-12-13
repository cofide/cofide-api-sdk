// Copyright 2026 Cofide Limited.
// SPDX-License-Identifier: Apache-2.0

package fake

import (
	"context"

	trustzoneserversvcpb "github.com/cofide/cofide-api-sdk/gen/go/proto/connect/trust_zone_server_service/v1alpha1"
	trustzoneserverpb "github.com/cofide/cofide-api-sdk/gen/go/proto/trust_zone_server/v1alpha1"
	fakeconnect "github.com/cofide/cofide-api-sdk/pkg/connect/client/fake/connect"
	trustzoneserverv1alpha1 "github.com/cofide/cofide-api-sdk/pkg/connect/client/trustzoneserver/v1alpha1"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type fakeTrustZoneServerClient struct {
	fake *fakeconnect.FakeConnect
}

// New instantiates a new TrustZoneServerClient for communication with a fake Connect API.
func New(fake *fakeconnect.FakeConnect) trustzoneserverv1alpha1.TrustZoneServerClient {
	return &fakeTrustZoneServerClient{
		fake: fake,
	}
}

func (c *fakeTrustZoneServerClient) CreateTrustZoneServer(ctx context.Context, trustZoneServer *trustzoneserverpb.TrustZoneServer) (*trustzoneserverpb.TrustZoneServer, error) {
	c.fake.Mu.Lock()
	defer c.fake.Mu.Unlock()

	trustZoneServer = clone(trustZoneServer)
	trustZoneServer.Id = uuid.New().String()
	trustZoneServer.CreatedAt = timestamppb.Now()
	c.fake.TrustZoneServers[trustZoneServer.GetId()] = trustZoneServer
	return clone(trustZoneServer), nil
}

func (c *fakeTrustZoneServerClient) DestroyTrustZoneServer(ctx context.Context, trustZoneServerID string) error {
	c.fake.Mu.Lock()
	defer c.fake.Mu.Unlock()

	existing, ok := c.fake.TrustZoneServers[trustZoneServerID]
	if !ok {
		return status.Error(codes.NotFound, "trust zone server not found")
	}
	existing.DeletedAt = timestamppb.Now()
	return nil
}

func (c *fakeTrustZoneServerClient) GetTrustZoneServer(ctx context.Context, trustZoneServerID string) (*trustzoneserverpb.TrustZoneServer, error) {
	c.fake.Mu.Lock()
	defer c.fake.Mu.Unlock()

	trustZoneServer, ok := c.fake.TrustZoneServers[trustZoneServerID]
	if !ok {
		return nil, status.Error(codes.NotFound, "")
	}
	return clone(trustZoneServer), nil
}

func (c *fakeTrustZoneServerClient) ListTrustZoneServers(ctx context.Context, filter *trustzoneserversvcpb.ListTrustZoneServersRequest_Filter) ([]*trustzoneserverpb.TrustZoneServer, error) {
	c.fake.Mu.Lock()
	defer c.fake.Mu.Unlock()

	trustZoneServers := []*trustzoneserverpb.TrustZoneServer{}
	for trustZoneServer := range fakeconnect.SortedValues(c.fake.TrustZoneServers) {
		if c.trustZoneServerMatches(trustZoneServer, filter) {
			trustZoneServers = append(trustZoneServers, clone(trustZoneServer))
		}
	}
	return trustZoneServers, nil
}

func (c *fakeTrustZoneServerClient) trustZoneServerMatches(trustZoneServer *trustzoneserverpb.TrustZoneServer, filter *trustzoneserversvcpb.ListTrustZoneServersRequest_Filter) bool {
	if filter == nil {
		return true
	}
	if filter.OrgId != "" {
		// Org ID field should be read only for clients, so it may not be set on the stored trust zone server
		// If it is, use that to filter by
		// Otherwise filter by the org ID of a linked trust zone (if one exists)
		serverOrgId := trustZoneServer.GetOrgId()
		if serverOrgId == "" {
			trustZone, ok := c.fake.TrustZones[trustZoneServer.GetTrustZoneId()]
			if ok {
				serverOrgId = trustZone.GetOrgId()
			}
		}
		if serverOrgId != filter.OrgId {
			return false
		}
	}
	if filter.TrustZoneId != "" && trustZoneServer.GetTrustZoneId() != filter.TrustZoneId {
		return false
	}
	if filter.ClusterId != "" && trustZoneServer.GetClusterId() != filter.ClusterId {
		return false
	}
	return true
}

func (c *fakeTrustZoneServerClient) UpdateTrustZoneServer(ctx context.Context, trustZoneServer *trustzoneserverpb.TrustZoneServer, updateMask *trustzoneserversvcpb.UpdateTrustZoneServerRequest_UpdateMask) (*trustzoneserverpb.TrustZoneServer, error) {
	c.fake.Mu.Lock()
	defer c.fake.Mu.Unlock()

	existing, ok := c.fake.TrustZoneServers[trustZoneServer.GetId()]
	if !ok {
		return nil, status.Error(codes.NotFound, "trust zone server not found")
	}

	var new *trustzoneserverpb.TrustZoneServer
	if updateMask == nil {
		new = clone(trustZoneServer)
	} else {
		new = clone(existing)
		if updateMask.GetHelmValues() {
			new.HelmValues = proto.Clone(trustZoneServer.GetHelmValues()).(*structpb.Struct)
		}
		// As update of other fields is supported, update the ones set in the update mask here
	}

	new.LastUpdatedAt = timestamppb.Now()

	// Existing may have been partially updated or entirely replaced, so explicitly set it to cover both cases
	c.fake.TrustZoneServers[trustZoneServer.GetId()] = new
	return clone(new), nil
}

func (c *fakeTrustZoneServerClient) UpdateTrustZoneServerStatus(ctx context.Context, trustZoneServerID string, newStatus trustzoneserverpb.TrustZoneServerStatus) error {
	c.fake.Mu.Lock()
	defer c.fake.Mu.Unlock()

	existing, ok := c.fake.TrustZoneServers[trustZoneServerID]
	if !ok {
		return status.Error(codes.NotFound, "trust zone server not found")
	}

	if newStatus == trustzoneserverpb.TrustZoneServerStatus_TRUST_ZONE_SERVER_STATUS_DELETED {
		delete(c.fake.TrustZoneServers, trustZoneServerID)
	} else {
		existing.Status = &trustzoneserverpb.TrustZoneServer_Status{
			Status:             newStatus,
			LastTransitionTime: timestamppb.Now(),
		}
	}

	return nil
}

// CreateJoinToken is not yet implemented by the fake, and returns an Unimplemented error.
func (c *fakeTrustZoneServerClient) CreateJoinToken(ctx context.Context, trustZoneServerID string) (string, error) {
	return "", status.Error(codes.Unimplemented, "CreateJoinToken is not implemented by the fake TrustZoneServerClient")
}

func clone(trustZoneServer *trustzoneserverpb.TrustZoneServer) *trustzoneserverpb.TrustZoneServer {
	return proto.Clone(trustZoneServer).(*trustzoneserverpb.TrustZoneServer)
}
