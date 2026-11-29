// Copyright 2025 Cofide Limited.
// SPDX-License-Identifier: Apache-2.0

// Package v1alpha1 implements a fake v1alpha1 TrustZoneService handler for the fake Connect.
package v1alpha1

import (
	"context"
	"net/http"

	"connectrpc.com/connect"
	trustzonev1beta1pb "github.com/cofide/cofide-api-sdk/gen/go/cofide/trust_zone/v1beta1"
	trustzonesvcpb "github.com/cofide/cofide-api-sdk/gen/go/proto/connect/trust_zone_service/v1alpha1"
	"github.com/cofide/cofide-api-sdk/gen/go/proto/connect/trust_zone_service/v1alpha1/v1alpha1connect"
	fakeconnect "github.com/cofide/cofide-api-sdk/pkg/connect/fake"
	fakeserver "github.com/cofide/cofide-api-sdk/pkg/connect/fake/server"
	trustbundlev1beta1 "github.com/cofide/cofide-api-sdk/pkg/trustbundle/v1beta1"
)

// Handler returns a fake v1alpha1 TrustZoneService handler using the state of a fake Connect API.
func Handler(fake *fakeconnect.FakeConnect) fakeserver.Handler {
	return func(opts ...connect.HandlerOption) (string, http.Handler) {
		return v1alpha1connect.NewTrustZoneServiceHandler(&handler{fake: fake}, opts...)
	}
}

// handler translates v1alpha1 requests to the fake Connect, which stores trust zones as v1beta1.
type handler struct {
	v1alpha1connect.UnimplementedTrustZoneServiceHandler
	fake *fakeconnect.FakeConnect
}

func (s *handler) CreateTrustZone(ctx context.Context, req *connect.Request[trustzonesvcpb.CreateTrustZoneRequest]) (*connect.Response[trustzonesvcpb.CreateTrustZoneResponse], error) {
	created, err := s.fake.CreateTrustZone(toV1Beta1(req.Msg.GetTrustZone()))
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&trustzonesvcpb.CreateTrustZoneResponse{TrustZone: fromV1Beta1(created)}), nil
}

func (s *handler) DestroyTrustZone(ctx context.Context, req *connect.Request[trustzonesvcpb.DestroyTrustZoneRequest]) (*connect.Response[trustzonesvcpb.DestroyTrustZoneResponse], error) {
	if err := s.fake.DeleteTrustZone(req.Msg.GetTrustZoneId()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&trustzonesvcpb.DestroyTrustZoneResponse{}), nil
}

func (s *handler) GetTrustZone(ctx context.Context, req *connect.Request[trustzonesvcpb.GetTrustZoneRequest]) (*connect.Response[trustzonesvcpb.GetTrustZoneResponse], error) {
	trustZone, err := s.fake.GetTrustZone(req.Msg.GetTrustZoneId())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&trustzonesvcpb.GetTrustZoneResponse{TrustZone: fromV1Beta1(trustZone)}), nil
}

func (s *handler) ListTrustZones(ctx context.Context, req *connect.Request[trustzonesvcpb.ListTrustZonesRequest]) (*connect.Response[trustzonesvcpb.ListTrustZonesResponse], error) {
	trustZones := s.fake.ListTrustZones(func(trustZone *trustzonev1beta1pb.TrustZone) bool {
		return trustZoneMatches(trustZone, req.Msg.GetFilter())
	})
	resp := &trustzonesvcpb.ListTrustZonesResponse{}
	for _, trustZone := range trustZones {
		resp.TrustZones = append(resp.TrustZones, fromV1Beta1(trustZone))
	}
	return connect.NewResponse(resp), nil
}

func trustZoneMatches(trustZone *trustzonev1beta1pb.TrustZone, filter *trustzonesvcpb.ListTrustZonesRequest_Filter) bool {
	if filter == nil {
		return true
	}
	if filter.Name != nil && trustZone.GetName() != *filter.Name {
		return false
	}
	if filter.OrgId != nil && trustZone.GetOrgId() != *filter.OrgId {
		return false
	}
	if filter.TrustDomain != nil && trustZone.GetTrustDomain() != *filter.TrustDomain {
		return false
	}
	return true
}

// UpdateTrustZone updates every updatable field of the trust zone, as the v1alpha1 API has no update mask.
func (s *handler) UpdateTrustZone(ctx context.Context, req *connect.Request[trustzonesvcpb.UpdateTrustZoneRequest]) (*connect.Response[trustzonesvcpb.UpdateTrustZoneResponse], error) {
	update := toV1Beta1(req.Msg.GetTrustZone())
	updated, err := s.fake.UpdateTrustZone(update.GetId(), update, nil)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&trustzonesvcpb.UpdateTrustZoneResponse{TrustZone: fromV1Beta1(updated)}), nil
}

func (s *handler) RegisterAgent(ctx context.Context, req *connect.Request[trustzonesvcpb.RegisterAgentRequest]) (*connect.Response[trustzonesvcpb.RegisterAgentResponse], error) {
	agent := req.Msg.GetAgent()
	agentID, err := s.fake.RegisterAgent(agent.GetTrustZoneId(), agent.GetClusterId(), req.Msg.GetAgentToken(), trustbundlev1beta1.FromSPIRE(req.Msg.GetBundle()))
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&trustzonesvcpb.RegisterAgentResponse{AgentId: agentID}), nil
}

func (s *handler) RegisterTrustZoneServer(ctx context.Context, req *connect.Request[trustzonesvcpb.RegisterTrustZoneServerRequest]) (*connect.Response[trustzonesvcpb.RegisterTrustZoneServerResponse], error) {
	bundle := trustbundlev1beta1.FromSPIRE(req.Msg.GetBundle())
	if err := s.fake.RegisterTrustZoneServerBundle(req.Msg.GetTrustZoneServerId(), req.Msg.GetTrustZoneServer().GetClusterId(), bundle); err != nil {
		return nil, err
	}
	return connect.NewResponse(&trustzonesvcpb.RegisterTrustZoneServerResponse{}), nil
}

func (s *handler) UpdateTrustZoneBundle(ctx context.Context, req *connect.Request[trustzonesvcpb.UpdateTrustZoneBundleRequest]) (*connect.Response[trustzonesvcpb.UpdateTrustZoneBundleResponse], error) {
	if err := s.fake.UpdateTrustZoneBundle(req.Msg.GetTrustZoneId(), trustbundlev1beta1.FromSPIRE(req.Msg.GetBundle())); err != nil {
		return nil, err
	}
	return connect.NewResponse(&trustzonesvcpb.UpdateTrustZoneBundleResponse{}), nil
}
