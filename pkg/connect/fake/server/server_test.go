// Copyright 2026 Cofide Limited.
// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"connectrpc.com/connect"
	trustzonepb "github.com/cofide/cofide-api-sdk/gen/go/cofide/trust_zone/v1beta1"
	"github.com/cofide/cofide-api-sdk/gen/go/cofide/trust_zone/v1beta1/v1beta1connect"
	trustzonev1beta1 "github.com/cofide/cofide-api-sdk/pkg/connect/client/trustzone/v1beta1"
	fakeconnect "github.com/cofide/cofide-api-sdk/pkg/connect/fake"
	"github.com/cofide/cofide-api-sdk/pkg/connect/fake/clientset"
	"github.com/cofide/cofide-api-sdk/pkg/connect/fake/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const getTrustZone = v1beta1connect.TrustZoneServiceGetTrustZoneProcedure

func TestServe_StatusErrors(t *testing.T) {
	t.Parallel()
	client := clientset.New(t, fakeconnect.New()).TrustZoneV1Beta1()

	// The fake Connect returns a gRPC status error, which keeps its code on the way to the client.
	_, err := client.GetTrustZone(t.Context(), "missing")
	assert.Equal(t, codes.NotFound, status.Code(err))
	assert.Equal(t, `trust zone "missing" not found`, status.Convert(err).Message())
}

// panickingHandler is a TrustZoneService handler whose GetTrustZone panics.
type panickingHandler struct {
	v1beta1connect.UnimplementedTrustZoneServiceHandler
}

func (panickingHandler) GetTrustZone(context.Context, *connect.Request[trustzonepb.GetTrustZoneRequest]) (*connect.Response[trustzonepb.GetTrustZoneResponse], error) {
	panic("handler bug")
}

// recordingT is a testing.TB that records errors instead of failing the test.
type recordingT struct {
	testing.TB
	errors []string
}

func (r *recordingT) Errorf(format string, args ...any) {
	r.errors = append(r.errors, fmt.Sprintf(format, args...))
}

func TestServe_HandlerPanicFailsTest(t *testing.T) {
	t.Parallel()
	rt := &recordingT{TB: t}
	conn := server.Serve(rt, fakeconnect.New(), func(opts ...connect.HandlerOption) (string, http.Handler) {
		return v1beta1connect.NewTrustZoneServiceHandler(panickingHandler{}, opts...)
	})

	_, err := trustzonev1beta1.New(conn).GetTrustZone(t.Context(), "tz-1")
	assert.Equal(t, codes.Internal, status.Code(err))
	if assert.Len(t, rt.errors, 1) {
		assert.Contains(t, rt.errors[0], "handler bug")
	}
}

func TestIntercept(t *testing.T) {
	t.Parallel()
	fake := fakeconnect.New()
	client := clientset.New(t, fake).TrustZoneV1Beta1()

	t.Run("injected failure", func(t *testing.T) {
		fake.Intercept(t, getTrustZone, func(context.Context, connect.AnyRequest) error {
			return connect.NewError(connect.CodeUnavailable, errors.New("injected"))
		})

		_, err := client.GetTrustZone(t.Context(), "missing")
		assert.Equal(t, codes.Unavailable, status.Code(err))
	})

	// The interceptor is removed when the test that registered it ends.
	_, err := client.GetTrustZone(t.Context(), "missing")
	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestIntercept_Deadline(t *testing.T) {
	t.Parallel()
	fake := fakeconnect.New()
	client := clientset.New(t, fake).TrustZoneV1Beta1()
	fake.Intercept(t, getTrustZone, func(ctx context.Context, _ connect.AnyRequest) error {
		<-ctx.Done()
		return ctx.Err()
	})

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err := client.GetTrustZone(ctx, "tz-1")
	assert.Equal(t, codes.DeadlineExceeded, status.Code(err))
}

func TestIntercept_Metadata(t *testing.T) {
	t.Parallel()
	fake := fakeconnect.New()
	client := clientset.New(t, fake).TrustZoneV1Beta1()

	var got string
	fake.Intercept(t, getTrustZone, func(_ context.Context, req connect.AnyRequest) error {
		got = req.Header().Get("agent-id")
		return nil
	})

	// The client's outgoing gRPC metadata arrives as request headers.
	ctx := metadata.AppendToOutgoingContext(t.Context(), "agent-id", "agent-1")
	_, err := client.GetTrustZone(ctx, "missing")
	require.Error(t, err)
	assert.Equal(t, "agent-1", got)
}
