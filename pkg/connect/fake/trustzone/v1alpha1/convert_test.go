// Copyright 2026 Cofide Limited.
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"testing"

	trustzonepb "github.com/cofide/cofide-api-sdk/gen/go/cofide/trust_zone/v1beta1"
	trustzonev1alpha1pb "github.com/cofide/cofide-api-sdk/gen/go/proto/trust_zone/v1alpha1"
	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// The conversions are tested through the v1alpha1 client, in handler_test.go. These tests guard against changes to the
// messages that the client couldn't detect.

// TestFieldsConverted checks that the conversion covers every field of both
// messages, so that a field added to either fails here rather than being
// dropped by conversion. Update the conversion and this list together.
func TestFieldsConverted(t *testing.T) {
	assert.ElementsMatch(t, []protoreflect.Name{
		"id", "org_id", "name", "trust_domain", "bundle_endpoint_url", "jwt_issuer_url",
		"bundle_endpoint_profile", "is_management_zone", "created_at", "last_updated_at",
	}, fieldNames((&trustzonepb.TrustZone{}).ProtoReflect().Descriptor()))
	assert.ElementsMatch(t, []protoreflect.Name{
		"id", "org_id", "name", "trust_domain", "bundle_endpoint_url", "jwt_issuer",
		"bundle_endpoint_profile", "is_management_zone", "created_at", "last_updated_at",
		"bundle",
	}, fieldNames((&trustzonev1alpha1pb.TrustZone{}).ProtoReflect().Descriptor()))
}

// TestBundleEndpointProfilesMatch checks that the two BundleEndpointProfile
// enums have the same values, since the conversion maps them by number.
func TestBundleEndpointProfilesMatch(t *testing.T) {
	v1alpha1Values := trustzonev1alpha1pb.BundleEndpointProfile(0).Descriptor().Values()
	v1beta1Values := trustzonepb.BundleEndpointProfile(0).Descriptor().Values()
	assert.Equal(t, v1alpha1Values.Len(), v1beta1Values.Len())
	for i := range v1alpha1Values.Len() {
		value := v1alpha1Values.Get(i)
		assert.Equal(t, value.Name(), v1beta1Values.ByNumber(value.Number()).Name())
	}
}

func fieldNames(desc protoreflect.MessageDescriptor) []protoreflect.Name {
	var names []protoreflect.Name
	fields := desc.Fields()
	for i := range fields.Len() {
		names = append(names, fields.Get(i).Name())
	}
	return names
}
