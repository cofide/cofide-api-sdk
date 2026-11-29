// Copyright 2026 Cofide Limited.
// SPDX-License-Identifier: Apache-2.0

package fieldbehavior_test

import (
	"testing"

	trustzonepb "github.com/cofide/cofide-api-sdk/gen/go/cofide/trust_zone/v1beta1"
	"github.com/cofide/cofide-api-sdk/pkg/connect/fake/fieldbehavior"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func trustZone() *trustzonepb.TrustZone {
	return &trustzonepb.TrustZone{OrgId: "org-1", Name: "tz", TrustDomain: "example.org"}
}

func requireStatus(t *testing.T, err error, code codes.Code, message string) {
	t.Helper()
	require.Error(t, err)
	assert.Equal(t, code, status.Code(err))
	assert.Equal(t, message, status.Convert(err).Message())
}

func TestCheckRequired(t *testing.T) {
	t.Parallel()

	require.NoError(t, fieldbehavior.CheckRequired(trustZone()))

	missingName := trustZone()
	missingName.Name = ""
	requireStatus(t, fieldbehavior.CheckRequired(missingName), codes.InvalidArgument, "name is required")

	requireStatus(t, fieldbehavior.CheckRequired(&trustzonepb.CreateTrustZoneRequest{}), codes.InvalidArgument, "trust_zone is required")

	// Only the request's own fields are checked, since an update need not repeat immutable required fields.
	require.NoError(t, fieldbehavior.CheckRequired(&trustzonepb.UpdateTrustZoneRequest{TrustZone: &trustzonepb.TrustZone{Id: "tz-1"}}))
}

func TestClearOutputOnly(t *testing.T) {
	t.Parallel()
	tz := trustZone()
	tz.Id = "tz-1"
	tz.BundleEndpointUrl = "https://example.org"
	tz.JwtIssuerUrl = "https://example.org"
	tz.BundleEndpointProfile = trustzonepb.BundleEndpointProfile_BUNDLE_ENDPOINT_PROFILE_HTTPS_WEB
	tz.IsManagementZone = true
	tz.CreatedAt = timestamppb.Now()
	tz.LastUpdatedAt = timestamppb.Now()

	fieldbehavior.ClearOutputOnly(tz)

	want := trustZone()
	want.IsManagementZone = true
	assert.True(t, proto.Equal(want, tz), "got %v", tz)
}

func TestApplyUpdate(t *testing.T) {
	t.Parallel()

	// The update tries to change every field, but only name is updatable.
	update := &trustzonepb.TrustZone{
		Id:               "other",
		OrgId:            "other-org",
		Name:             "new",
		TrustDomain:      "other.example.org",
		IsManagementZone: true,
		CreatedAt:        timestamppb.Now(),
	}
	renamed := trustZone()
	renamed.Name = "new"

	tests := []struct {
		name        string
		mask        *trustzonepb.TrustZoneUpdateMask
		want        *trustzonepb.TrustZone
		wantChanged bool
	}{
		{name: "no mask replaces every updatable field", mask: nil, want: renamed, wantChanged: true},
		{name: "mask selecting name", mask: &trustzonepb.TrustZoneUpdateMask{Name: true}, want: renamed, wantChanged: true},
		{name: "mask selecting nothing", mask: &trustzonepb.TrustZoneUpdateMask{}, want: trustZone(), wantChanged: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stored := trustZone()

			changed, err := fieldbehavior.ApplyUpdate(stored, update, tt.mask)
			require.NoError(t, err)
			assert.Equal(t, tt.wantChanged, changed)
			assert.True(t, proto.Equal(tt.want, stored), "got %v", stored)
		})
	}
}

func TestApplyUpdate_ClearsUnsetField(t *testing.T) {
	t.Parallel()
	stored := trustZone()

	changed, err := fieldbehavior.ApplyUpdate(stored, &trustzonepb.TrustZone{}, &trustzonepb.TrustZoneUpdateMask{Name: true})
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Empty(t, stored.GetName())
}

func TestApplyUpdate_MaskErrors(t *testing.T) {
	t.Parallel()

	_, err := fieldbehavior.ApplyUpdate(trustZone(), trustZone(), mask(t, "trust_domain"))
	requireStatus(t, err, codes.InvalidArgument, "trust_domain cannot be updated")

	_, err = fieldbehavior.ApplyUpdate(trustZone(), trustZone(), mask(t, "missing"))
	require.Error(t, err)
	assert.Equal(t, codes.Internal, status.Code(err))
}

// mask returns an update mask message with one bool field, set to true, since no real mask selects a field that
// isn't updatable.
func mask(t *testing.T, field string) proto.Message {
	t.Helper()
	file, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name:    proto.String("mask_test.proto"),
		Package: proto.String("test"),
		Syntax:  proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{
			Name: proto.String("Mask"),
			Field: []*descriptorpb.FieldDescriptorProto{{
				Name:     proto.String(field),
				Number:   proto.Int32(1),
				Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
				Type:     descriptorpb.FieldDescriptorProto_TYPE_BOOL.Enum(),
				JsonName: proto.String(field),
			}},
		}},
	}, nil)
	require.NoError(t, err)

	desc := file.Messages().Get(0)
	msg := dynamicpb.NewMessage(desc)
	msg.Set(desc.Fields().Get(0), protoreflect.ValueOfBool(true))
	return msg
}
