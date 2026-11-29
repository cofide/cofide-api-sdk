// Copyright 2026 Cofide Limited.
// SPDX-License-Identifier: Apache-2.0

// Package server serves fake Connect handlers to the real SDK clients in tests.
package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime/debug"
	"testing"

	"connectrpc.com/connect"
	fakeconnect "github.com/cofide/cofide-api-sdk/pkg/connect/fake"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

// Handler mounts a connect-go service handler, as the generated New...ServiceHandler functions do.
type Handler func(opts ...connect.HandlerOption) (string, http.Handler)

// Serve serves handlers on a test server, closed when the test ends, and returns a gRPC client connection to it.
//
// The server speaks unencrypted HTTP/2, which gRPC clients need. Calls pass through the fake Connect's interceptor,
// which lets tests inject failures.
//
// A handler that panics fails the test, rather than showing up only as a transport error in the client. Once the module
// requires Go 1.27, httptest.NewTestServer and Start could replace NewUnstartedServer.
func Serve(t testing.TB, fake *fakeconnect.FakeConnect, handlers ...Handler) *grpc.ClientConn {
	t.Helper()

	opts := []connect.HandlerOption{
		connect.WithInterceptors(statusErrors{}, fake.Interceptor()),
		connect.WithRecover(func(_ context.Context, spec connect.Spec, _ http.Header, r any) error {
			t.Errorf("fake Connect handler for %s panicked: %v\n%s", spec.Procedure, r, debug.Stack())
			return connect.NewError(connect.CodeInternal, fmt.Errorf("handler panicked: %v", r))
		}),
	}
	mux := http.NewServeMux()
	for _, handler := range handlers {
		mux.Handle(handler(opts...))
	}

	srv := httptest.NewUnstartedServer(mux)
	srv.Config.Protocols = new(http.Protocols)
	srv.Config.Protocols.SetUnencryptedHTTP2(true)
	srv.Start()
	t.Cleanup(srv.Close)

	conn, err := grpc.NewClient("passthrough:///"+srv.Listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("connecting to fake Connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// statusErrors converts gRPC status errors returned by a handler to connect-go errors with the same code. connect-go
// would otherwise report them as Unknown, and the fake Connect returns gRPC status errors so that the fake clients not
// yet served by handlers can share its code.
type statusErrors struct{}

func (statusErrors) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		resp, err := next(ctx, req)
		return resp, toConnectError(err)
	}
}

func (statusErrors) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (statusErrors) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		return toConnectError(next(ctx, conn))
	}
}

func toConnectError(err error) error {
	if err == nil {
		return nil
	}
	if connectErr := new(connect.Error); errors.As(err, &connectErr) {
		return err
	}
	if st, ok := status.FromError(err); ok {
		// connect-go's codes have the same values as gRPC's.
		return connect.NewError(connect.Code(st.Code()), errors.New(st.Message()))
	}
	return err
}
