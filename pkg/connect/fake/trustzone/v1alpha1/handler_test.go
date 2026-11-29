// Copyright 2025 Cofide Limited.
// SPDX-License-Identifier: Apache-2.0

package v1alpha1_test

import (
	"context"
	"testing"

	trustbundlev1beta1pb "github.com/cofide/cofide-api-sdk/gen/go/cofide/common/trust_bundle/v1beta1"
	trustzonev1beta1pb "github.com/cofide/cofide-api-sdk/gen/go/cofide/trust_zone/v1beta1"
	clusterpb "github.com/cofide/cofide-api-sdk/gen/go/proto/cluster/v1alpha1"
	trustzonesvcpb "github.com/cofide/cofide-api-sdk/gen/go/proto/connect/trust_zone_service/v1alpha1"
	trustzonepb "github.com/cofide/cofide-api-sdk/gen/go/proto/trust_zone/v1alpha1"
	trustzoneserverpb "github.com/cofide/cofide-api-sdk/gen/go/proto/trust_zone_server/v1alpha1"
	"github.com/cofide/cofide-api-sdk/pkg/connect/client/test"
	fakeconnect "github.com/cofide/cofide-api-sdk/pkg/connect/fake"
	"github.com/cofide/cofide-api-sdk/pkg/connect/fake/clientset"
	trustbundlev1beta1 "github.com/cofide/cofide-api-sdk/pkg/trustbundle/v1beta1"
	"github.com/spiffe/spire-api-sdk/proto/spire/api/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func Test_fakeTrustZoneClient_CreateTrustZone(t *testing.T) {
	fake := fakeconnect.New()
	client := clientset.New(t, fake).TrustZoneV1Alpha1()
	ctx := context.Background()

	fake.Organizations[test.FakeOrganizationID] = test.FakeOrganization()
	trustZone := test.FakeTrustZone()

	createdTrustZone, err := client.CreateTrustZone(ctx, trustZone)
	require.NoError(t, err)
	assert.NotNil(t, createdTrustZone.GetCreatedAt())
	trustZone.Id = createdTrustZone.Id
	trustZone.CreatedAt = createdTrustZone.CreatedAt
	assert.EqualExportedValues(t, trustZone, createdTrustZone)
	got, err := client.GetTrustZone(ctx, createdTrustZone.GetId())
	require.NoError(t, err)
	assert.EqualExportedValues(t, trustZone, got)
}

func Test_fakeTrustZoneClient_CreateTrustZone_Errors(t *testing.T) {
	fake := fakeconnect.New()
	client := clientset.New(t, fake).TrustZoneV1Alpha1()
	fake.Organizations[test.FakeOrganizationID] = test.FakeOrganization()

	// Connect applies the same rules to a trust zone whichever API version creates it.
	tests := map[string]func(*trustzonepb.TrustZone){
		"organization does not exist": func(tz *trustzonepb.TrustZone) { tz.OrgId = test.PtrOf("missing") },
		"empty name":                  func(tz *trustzonepb.TrustZone) { tz.Name = "" },
		"empty trust domain":          func(tz *trustzonepb.TrustZone) { tz.TrustDomain = "" },
	}
	for name, modify := range tests {
		t.Run(name, func(t *testing.T) {
			trustZone := test.FakeTrustZone()
			modify(trustZone)

			_, err := client.CreateTrustZone(t.Context(), trustZone)
			require.Error(t, err)
			assert.Equal(t, codes.InvalidArgument, status.Code(err))
		})
	}
	assert.Empty(t, fake.TrustZones.Snapshot())
}

func Test_fakeTrustZoneClient_UpdateTrustZone(t *testing.T) {
	fake := fakeconnect.New()
	client := clientset.New(t, fake).TrustZoneV1Alpha1()
	stored := test.FakeTrustZoneV1Beta1()
	require.NoError(t, fake.TrustZones.Seed(stored.GetId(), stored))

	// The v1alpha1 API has no update mask, so an update replaces every updatable field, of which name is the only one.
	update := test.FakeTrustZone()
	update.Name = "new-name"
	update.OrgId = test.PtrOf("other-org")
	update.TrustDomain = "other.trust.domain"

	updated, err := client.UpdateTrustZone(t.Context(), update)
	require.NoError(t, err)
	assert.Equal(t, "new-name", updated.GetName())
	assert.Equal(t, test.FakeOrganizationID, updated.GetOrgId())
	assert.Equal(t, test.FakeTrustDomain, updated.GetTrustDomain())
	assert.NotNil(t, updated.GetLastUpdatedAt())
}

func Test_fakeTrustZoneClient_DestroyTrustZone(t *testing.T) {
	fake := fakeconnect.New()
	client := clientset.New(t, fake).TrustZoneV1Alpha1()
	ctx := context.Background()

	err := client.DestroyTrustZone(ctx, test.FakeTrustZoneID)
	require.Error(t, err)

	require.NoError(t, fake.TrustZones.Seed(test.FakeTrustZoneID, test.FakeTrustZoneV1Beta1()))
	require.NoError(t, fake.TrustZoneBundles.Seed(test.FakeTrustZoneID, &trustbundlev1beta1pb.Bundle{TrustDomain: test.FakeTrustDomain}))
	fake.AgentJoinTokens[test.FakeTrustZoneID] = map[string]string{test.FakeClusterID: test.FakeAgentToken}

	err = client.DestroyTrustZone(ctx, test.FakeTrustZoneID)
	require.NoError(t, err)
	assert.NotContains(t, fake.TrustZones.Snapshot(), test.FakeTrustZoneID)
	assert.NotContains(t, fake.TrustZoneBundles.Snapshot(), test.FakeTrustZoneID)
	assert.NotContains(t, fake.AgentJoinTokens, test.FakeTrustZoneID)
}

func Test_fakeTrustZoneClient_GetTrustZone(t *testing.T) {
	fake := fakeconnect.New()
	client := clientset.New(t, fake).TrustZoneV1Alpha1()
	ctx := context.Background()

	trustZone := test.FakeTrustZone()

	_, err := client.GetTrustZone(ctx, test.FakeTrustZoneID)
	require.Error(t, err)

	require.NoError(t, fake.TrustZones.Seed(test.FakeTrustZoneID, test.FakeTrustZoneV1Beta1()))

	gotTrustZone, err := client.GetTrustZone(ctx, test.FakeTrustZoneID)
	require.NoError(t, err)
	assert.EqualExportedValues(t, trustZone, gotTrustZone)
	assert.EqualExportedValues(t, test.FakeTrustZoneV1Beta1(), fake.TrustZones.Snapshot()[test.FakeTrustZoneID])
}

// Test_fakeTrustZoneClient_GetTrustZone_AllFields checks the conversion of every field from the stored v1beta1 trust
// zone, including the fields whose names differ between the versions.
func Test_fakeTrustZoneClient_GetTrustZone_AllFields(t *testing.T) {
	fake := fakeconnect.New()
	client := clientset.New(t, fake).TrustZoneV1Alpha1()
	require.NoError(t, fake.TrustZones.Seed("tz-id", &trustzonev1beta1pb.TrustZone{
		Id:                    "tz-id",
		OrgId:                 "org-id",
		Name:                  "tz-name",
		TrustDomain:           "example.org",
		BundleEndpointUrl:     "https://bundle.example.org",
		JwtIssuerUrl:          "https://issuer.example.org",
		BundleEndpointProfile: trustzonev1beta1pb.BundleEndpointProfile_BUNDLE_ENDPOINT_PROFILE_HTTPS_WEB,
		IsManagementZone:      true,
		CreatedAt:             &timestamppb.Timestamp{Seconds: 1700000000},
		LastUpdatedAt:         &timestamppb.Timestamp{Seconds: 1700000001},
	}))

	got, err := client.GetTrustZone(t.Context(), "tz-id")
	require.NoError(t, err)
	assert.EqualExportedValues(t, &trustzonepb.TrustZone{
		Id:                    test.PtrOf("tz-id"),
		OrgId:                 test.PtrOf("org-id"),
		Name:                  "tz-name",
		TrustDomain:           "example.org",
		BundleEndpointUrl:     test.PtrOf("https://bundle.example.org"),
		JwtIssuer:             test.PtrOf("https://issuer.example.org"),
		BundleEndpointProfile: test.PtrOf(trustzonepb.BundleEndpointProfile_BUNDLE_ENDPOINT_PROFILE_HTTPS_WEB),
		IsManagementZone:      true,
		CreatedAt:             &timestamppb.Timestamp{Seconds: 1700000000},
		LastUpdatedAt:         &timestamppb.Timestamp{Seconds: 1700000001},
	}, got)
}

func Test_fakeTrustZoneClient_NoTrustZone(t *testing.T) {
	fake := fakeconnect.New()
	client := clientset.New(t, fake).TrustZoneV1Alpha1()

	// The v1alpha1 request doesn't mark the trust zone as required, so the fake Connect rejects a missing one.
	_, err := client.CreateTrustZone(t.Context(), nil)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = client.UpdateTrustZone(t.Context(), nil)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func Test_fakeTrustZoneClient_ListTrustZones(t *testing.T) {
	fake := fakeconnect.New()
	client := clientset.New(t, fake).TrustZoneV1Alpha1()
	ctx := context.Background()

	trustZone := test.FakeTrustZone()

	trustZones, err := client.ListTrustZones(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, trustZones)

	require.NoError(t, fake.TrustZones.Seed(test.FakeTrustZoneID, test.FakeTrustZoneV1Beta1()))

	trustZones, err = client.ListTrustZones(ctx, nil)
	require.NoError(t, err)
	assert.EqualExportedValues(t, []*trustzonepb.TrustZone{trustZone}, trustZones)
}

func Test_fakeTrustZoneClient_RegisterAgent(t *testing.T) {
	fake := fakeconnect.New()
	client := clientset.New(t, fake).TrustZoneV1Alpha1()
	ctx := context.Background()

	agent := fakeAgent()

	_, err := client.RegisterAgent(ctx, agent, test.FakeAgentToken, test.FakeBundle())
	require.Error(t, err)

	require.NoError(t, fake.TrustZones.Seed(test.FakeTrustZoneID, test.FakeTrustZoneV1Beta1()))
	fake.Clusters[test.FakeClusterID] = test.FakeCluster()

	// The join token must be one issued for the trust zone.
	_, err = client.RegisterAgent(ctx, agent, test.FakeAgentToken, test.FakeBundle())
	assert.Equal(t, codes.Unauthenticated, status.Code(err))

	fake.AgentJoinTokens[test.FakeTrustZoneID] = map[string]string{test.FakeClusterID: test.FakeAgentToken}
	agentID, err := client.RegisterAgent(ctx, agent, test.FakeAgentToken, test.FakeBundle())
	require.NoError(t, err)
	expectedAgent := test.FakeAgent()
	expectedAgent.Id = &agentID
	assert.EqualExportedValues(t, expectedAgent, fake.Agents[agentID])

	// Join tokens are single use, as in v1beta1.
	_, err = client.RegisterAgent(ctx, agent, test.FakeAgentToken, test.FakeBundle())
	assert.Equal(t, codes.Unauthenticated, status.Code(err))

	_, err = client.RegisterAgent(ctx, agent, test.FakeAgentToken, nil)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func Test_fakeTrustZoneClient_RegisterTrustZoneServer_Errors(t *testing.T) {
	fake := fakeconnect.New()
	client := clientset.New(t, fake).TrustZoneV1Alpha1()
	fake.Clusters["cluster-1"] = &clusterpb.Cluster{Id: test.PtrOf("cluster-1"), TrustZoneId: test.PtrOf("missing")}
	server := &trustzonesvcpb.TrustZoneServer{ClusterId: "cluster-1"}

	// The cluster's trust zone must exist, so that no bundle is stored for a trust zone that can never delete it.
	err := client.RegisterTrustZoneServer(t.Context(), server, test.FakeBundle(), "")
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	err = client.RegisterTrustZoneServer(t.Context(), server, nil, "")
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Empty(t, fake.TrustZoneBundles.Snapshot())
}

// Test_fakeTrustZoneClient_OutputOnlyFields checks that the v1alpha1 API, like v1beta1, ignores values for the fields
// Connect sets, although the v1alpha1 messages don't annotate them as output only.
func Test_fakeTrustZoneClient_OutputOnlyFields(t *testing.T) {
	fake := fakeconnect.New()
	client := clientset.New(t, fake).TrustZoneV1Alpha1()
	fake.Organizations[test.FakeOrganizationID] = test.FakeOrganization()

	trustZone := test.FakeTrustZone()
	trustZone.BundleEndpointUrl = test.PtrOf("https://bundle.example.org")
	trustZone.JwtIssuer = test.PtrOf("https://issuer.example.org")
	trustZone.BundleEndpointProfile = test.PtrOf(trustzonepb.BundleEndpointProfile_BUNDLE_ENDPOINT_PROFILE_HTTPS_WEB)
	created, err := client.CreateTrustZone(t.Context(), trustZone)
	require.NoError(t, err)
	assert.Nil(t, created.BundleEndpointUrl)
	assert.Nil(t, created.JwtIssuer)
	assert.Nil(t, created.BundleEndpointProfile)

	created.BundleEndpointUrl = test.PtrOf("https://bundle.example.org")
	updated, err := client.UpdateTrustZone(t.Context(), created)
	require.NoError(t, err)
	assert.Nil(t, updated.BundleEndpointUrl)
}

func Test_fakeTrustZoneClient_RegisterTrustZoneServer(t *testing.T) {
	t.Parallel()
	fake := fakeconnect.New()
	client := clientset.New(t, fake).TrustZoneV1Alpha1()

	trustZone1 := &trustzonev1beta1pb.TrustZone{Id: "trust-zone-1", Name: "trust-zone-1", TrustDomain: "trust-domain-1"}
	require.NoError(t, fake.TrustZones.Seed(trustZone1.GetId(), trustZone1))
	trustZone2 := &trustzonev1beta1pb.TrustZone{Id: "trust-zone-2", Name: "trust-zone-2", TrustDomain: "trust-domain-2"}
	require.NoError(t, fake.TrustZones.Seed(trustZone2.GetId(), trustZone2))
	cluster1 := &clusterpb.Cluster{Id: test.PtrOf("cluster-1"), TrustZoneId: test.PtrOf(trustZone1.GetId())}
	fake.Clusters[cluster1.GetId()] = cluster1
	trustZoneSever1 := &trustzoneserverpb.TrustZoneServer{Id: "trust-zone-server-1", TrustZoneId: trustZone2.GetId(), ClusterId: cluster1.GetId()}
	fake.TrustZoneServers[trustZoneSever1.GetId()] = trustZoneSever1

	type registrationInput struct {
		trustZoneServer   *trustzonesvcpb.TrustZoneServer
		bundle            *types.Bundle
		trustZoneServerID string
	}
	tests := []struct {
		name                      string
		input                     registrationInput
		expectedBundleTrustZoneID string
	}{
		{
			name: "Registration using cluster ID",
			input: registrationInput{
				trustZoneServer: &trustzonesvcpb.TrustZoneServer{ClusterId: cluster1.GetId()},
				bundle:          &types.Bundle{TrustDomain: trustZone1.GetTrustDomain()},
			},
			expectedBundleTrustZoneID: trustZone1.GetId(),
		},
		{
			name: "Registration using trust zone server ID",
			input: registrationInput{
				bundle:            &types.Bundle{TrustDomain: trustZone2.GetTrustDomain()},
				trustZoneServerID: trustZoneSever1.GetId(),
			},
			expectedBundleTrustZoneID: trustZone2.GetId(),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := client.RegisterTrustZoneServer(t.Context(), tt.input.trustZoneServer, tt.input.bundle, tt.input.trustZoneServerID)
			require.NoError(t, err)
			assert.EqualExportedValues(t, tt.input.bundle, trustbundlev1beta1.ToSPIRE(fake.TrustZoneBundles.Snapshot()[tt.expectedBundleTrustZoneID]))
		})
	}
}

func Test_fakeTrustZoneClient_UpdateTrustZoneBundle(t *testing.T) {
	fake := fakeconnect.New()
	client := clientset.New(t, fake).TrustZoneV1Alpha1()
	ctx := context.Background()

	fakeBundle := test.FakeBundle()
	err := client.UpdateTrustZoneBundle(ctx, test.FakeTrustZoneID, fakeBundle)
	require.Error(t, err)

	require.NoError(t, fake.TrustZones.Seed(test.FakeTrustZoneID, test.FakeTrustZoneV1Beta1()))

	err = client.UpdateTrustZoneBundle(ctx, test.FakeTrustZoneID, fakeBundle)
	require.NoError(t, err)
	assert.EqualExportedValues(t, fakeBundle, trustbundlev1beta1.ToSPIRE(fake.TrustZoneBundles.Snapshot()[test.FakeTrustZoneID]))

	fakeBundle.SequenceNumber = 42
	err = client.UpdateTrustZoneBundle(ctx, test.FakeTrustZoneID, fakeBundle)
	require.NoError(t, err)
	assert.EqualExportedValues(t, fakeBundle, trustbundlev1beta1.ToSPIRE(fake.TrustZoneBundles.Snapshot()[test.FakeTrustZoneID]))
}

func fakeAgent() *trustzonesvcpb.Agent {
	return &trustzonesvcpb.Agent{
		AgentId:     test.FakeAgentID,
		ClusterId:   test.FakeClusterID,
		TrustZoneId: test.FakeTrustZoneID,
	}
}
