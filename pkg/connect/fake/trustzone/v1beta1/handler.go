// Copyright 2026 Cofide Limited.
// SPDX-License-Identifier: Apache-2.0

// Package v1beta1 implements a fake v1beta1 TrustZoneService handler for the fake Connect.
package v1beta1

import (
	"context"
	"net/http"
	"slices"

	"connectrpc.com/connect"
	paginationpb "github.com/cofide/cofide-api-sdk/gen/go/cofide/common/pagination/v1beta1"
	trustbundlepb "github.com/cofide/cofide-api-sdk/gen/go/cofide/common/trust_bundle/v1beta1"
	trustzonepb "github.com/cofide/cofide-api-sdk/gen/go/cofide/trust_zone/v1beta1"
	"github.com/cofide/cofide-api-sdk/gen/go/cofide/trust_zone/v1beta1/v1beta1connect"
	"github.com/cofide/cofide-api-sdk/pkg/connect/client/pagination"
	fakeconnect "github.com/cofide/cofide-api-sdk/pkg/connect/fake"
	"github.com/cofide/cofide-api-sdk/pkg/connect/fake/fieldbehavior"
	fakepagination "github.com/cofide/cofide-api-sdk/pkg/connect/fake/pagination"
	fakeserver "github.com/cofide/cofide-api-sdk/pkg/connect/fake/server"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Handler returns a fake v1beta1 TrustZoneService handler using the state of a fake Connect API.
func Handler(fake *fakeconnect.FakeConnect) fakeserver.Handler {
	return func(opts ...connect.HandlerOption) (string, http.Handler) {
		return v1beta1connect.NewTrustZoneServiceHandler(&handler{fake: fake}, opts...)
	}
}

// handler implements the rules of the v1beta1 API, and leaves storage and the rules shared by all versions to the fake
// Connect.
type handler struct {
	v1beta1connect.UnimplementedTrustZoneServiceHandler
	fake *fakeconnect.FakeConnect
}

func (s *handler) CreateTrustZone(ctx context.Context, req *connect.Request[trustzonepb.CreateTrustZoneRequest]) (*connect.Response[trustzonepb.CreateTrustZoneResponse], error) {
	if err := fieldbehavior.CheckRequired(req.Msg); err != nil {
		return nil, err
	}
	created, err := s.fake.CreateTrustZone(req.Msg.GetTrustZone())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&trustzonepb.CreateTrustZoneResponse{TrustZone: created}), nil
}

func (s *handler) GetTrustZone(ctx context.Context, req *connect.Request[trustzonepb.GetTrustZoneRequest]) (*connect.Response[trustzonepb.GetTrustZoneResponse], error) {
	if err := fieldbehavior.CheckRequired(req.Msg); err != nil {
		return nil, err
	}
	var trustZone *trustzonepb.TrustZone
	var err error
	switch identifier := req.Msg.GetIdentifier().(type) {
	case *trustzonepb.GetTrustZoneRequest_TrustZoneId:
		trustZone, err = s.fake.GetTrustZone(identifier.TrustZoneId)
	case *trustzonepb.GetTrustZoneRequest_NameWithOrg:
		if err := fieldbehavior.CheckRequired(identifier.NameWithOrg); err != nil {
			return nil, err
		}
		trustZone, err = s.fake.GetTrustZoneByName(identifier.NameWithOrg.GetOrgId(), identifier.NameWithOrg.GetName())
	case *trustzonepb.GetTrustZoneRequest_TrustDomain:
		trustZone, err = s.fake.GetTrustZoneByTrustDomain(identifier.TrustDomain)
	default:
		return nil, status.Error(codes.InvalidArgument, "an identifier must be provided")
	}
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&trustzonepb.GetTrustZoneResponse{TrustZone: trustZone}), nil
}

func (s *handler) ListTrustZones(ctx context.Context, req *connect.Request[trustzonepb.ListTrustZonesRequest]) (*connect.Response[trustzonepb.ListTrustZonesResponse], error) {
	if err := fieldbehavior.CheckRequired(req.Msg); err != nil {
		return nil, err
	}
	orgIDs := req.Msg.GetFilter().GetOrgIds()
	trustZones := s.fake.ListTrustZones(func(trustZone *trustzonepb.TrustZone) bool {
		return len(orgIDs) == 0 || slices.Contains(orgIDs, trustZone.GetOrgId())
	})

	trustZones, next := fakepagination.Apply(
		trustZones,
		func(trustZone *trustzonepb.TrustZone) string { return trustZone.GetId() },
		pagination.Pagination{PageSize: req.Msg.GetPagination().GetPageSize(), Token: req.Msg.GetPagination().GetPageToken()},
	)
	return connect.NewResponse(&trustzonepb.ListTrustZonesResponse{
		TrustZones: trustZones,
		Pagination: &paginationpb.PageResponse{NextPageToken: next.Token},
	}), nil
}

func (s *handler) UpdateTrustZone(ctx context.Context, req *connect.Request[trustzonepb.UpdateTrustZoneRequest]) (*connect.Response[trustzonepb.UpdateTrustZoneResponse], error) {
	if err := fieldbehavior.CheckRequired(req.Msg); err != nil {
		return nil, err
	}
	trustZone := req.Msg.GetTrustZone()
	updated, err := s.fake.UpdateTrustZone(trustZone.GetId(), trustZone, req.Msg.GetUpdateMask())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&trustzonepb.UpdateTrustZoneResponse{TrustZone: updated}), nil
}

func (s *handler) DeleteTrustZone(ctx context.Context, req *connect.Request[trustzonepb.DeleteTrustZoneRequest]) (*connect.Response[trustzonepb.DeleteTrustZoneResponse], error) {
	if err := fieldbehavior.CheckRequired(req.Msg); err != nil {
		return nil, err
	}
	if err := s.fake.DeleteTrustZone(req.Msg.GetTrustZoneId()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&trustzonepb.DeleteTrustZoneResponse{}), nil
}

func (s *handler) PublishTrustZoneBundle(ctx context.Context, req *connect.Request[trustzonepb.PublishTrustZoneBundleRequest]) (*connect.Response[trustzonepb.PublishTrustZoneBundleResponse], error) {
	if err := fieldbehavior.CheckRequired(req.Msg); err != nil {
		return nil, err
	}
	if err := s.fake.PublishTrustZoneBundle(req.Msg.GetBundle()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&trustzonepb.PublishTrustZoneBundleResponse{}), nil
}

func (s *handler) RegisterCofideAgent(ctx context.Context, req *connect.Request[trustzonepb.RegisterCofideAgentRequest]) (*connect.Response[trustzonepb.RegisterCofideAgentResponse], error) {
	if err := fieldbehavior.CheckRequired(req.Msg); err != nil {
		return nil, err
	}
	var err error
	switch auth := req.Msg.GetAuth().(type) {
	case *trustzonepb.RegisterCofideAgentRequest_JoinToken:
		err = s.registerWithJoinToken(req.Msg.GetBundle(), auth.JoinToken)
	case *trustzonepb.RegisterCofideAgentRequest_K8SPsat:
		err = s.registerWithK8sPSAT(req.Msg.GetBundle(), auth.K8SPsat)
	default:
		err = errNoCredential
	}
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&trustzonepb.RegisterCofideAgentResponse{}), nil
}

func (s *handler) RegisterTrustZoneServer(ctx context.Context, req *connect.Request[trustzonepb.RegisterTrustZoneServerRequest]) (*connect.Response[trustzonepb.RegisterTrustZoneServerResponse], error) {
	if err := fieldbehavior.CheckRequired(req.Msg); err != nil {
		return nil, err
	}
	var err error
	switch auth := req.Msg.GetAuth().(type) {
	case *trustzonepb.RegisterTrustZoneServerRequest_JoinToken:
		err = s.registerWithJoinToken(req.Msg.GetBundle(), auth.JoinToken)
	case *trustzonepb.RegisterTrustZoneServerRequest_K8SPsat:
		err = s.registerWithK8sPSAT(req.Msg.GetBundle(), auth.K8SPsat)
	default:
		err = errNoCredential
	}
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&trustzonepb.RegisterTrustZoneServerResponse{}), nil
}

var errNoCredential = status.Error(codes.InvalidArgument, "a join token or k8s psat must be provided")

// registerWithJoinToken stores the bundle of a registration authenticated by a join token, which the fake Connect
// checks was issued for the trust zone.
func (s *handler) registerWithJoinToken(bundle *trustbundlepb.Bundle, joinToken string) error {
	if joinToken == "" {
		return status.Error(codes.InvalidArgument, "join token must be non-empty")
	}
	return s.fake.RegisterTrustZoneBundle(bundle, joinToken)
}

// registerWithK8sPSAT stores the bundle of a registration authenticated by a Kubernetes PSAT. The fake cannot verify
// a PSAT, so it accepts any non-empty one.
func (s *handler) registerWithK8sPSAT(bundle *trustbundlepb.Bundle, psat string) error {
	if psat == "" {
		return status.Error(codes.InvalidArgument, "k8s psat must be non-empty")
	}
	return s.fake.RegisterTrustZoneBundle(bundle, "")
}
