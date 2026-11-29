// Copyright 2026 Cofide Limited.
// SPDX-License-Identifier: Apache-2.0

package fake

import (
	"context"
	"slices"
	"sync"
	"testing"

	"connectrpc.com/connect"
)

// InterceptFunc runs before a call to a fake Connect handler. If it returns an error, the call fails with it instead
// of reaching the handler. req is nil for a streaming call.
type InterceptFunc func(ctx context.Context, req connect.AnyRequest) error

// interceptors holds the functions registered with Intercept. It has its own lock, rather than using Mu, so that a
// function that blocks never holds up other calls.
type interceptors struct {
	mu          sync.Mutex
	byProcedure map[string][]*InterceptFunc
}

// Intercept runs fn before each call to procedure until the test ends. Name the procedure by its generated constant,
// such as v1beta1connect.TrustZoneServiceCreateTrustZoneProcedure.
//
// Since fn is a function, it can fail only some calls, look at the request, sleep past the client's deadline, or block
// until the test releases it.
func (f *FakeConnect) Intercept(t testing.TB, procedure string, fn InterceptFunc) {
	t.Helper()
	i := &f.interceptors
	i.mu.Lock()
	defer i.mu.Unlock()

	if i.byProcedure == nil {
		i.byProcedure = make(map[string][]*InterceptFunc)
	}
	registered := &fn
	i.byProcedure[procedure] = append(i.byProcedure[procedure], registered)
	t.Cleanup(func() {
		i.mu.Lock()
		defer i.mu.Unlock()
		i.byProcedure[procedure] = slices.DeleteFunc(i.byProcedure[procedure], func(f *InterceptFunc) bool {
			return f == registered
		})
	})
}

// Interceptor returns a connect-go interceptor that runs the functions registered with Intercept.
func (f *FakeConnect) Interceptor() connect.Interceptor {
	return interceptor{f: f}
}

type interceptor struct {
	f *FakeConnect
}

func (in interceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if err := in.run(ctx, req.Spec().Procedure, req); err != nil {
			return nil, err
		}
		return next(ctx, req)
	}
}

func (in interceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (in interceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		if err := in.run(ctx, conn.Spec().Procedure, nil); err != nil {
			return err
		}
		return next(ctx, conn)
	}
}

// run calls the functions registered for procedure, without holding the lock, and returns the first error.
func (in interceptor) run(ctx context.Context, procedure string, req connect.AnyRequest) error {
	i := &in.f.interceptors
	i.mu.Lock()
	fns := slices.Clone(i.byProcedure[procedure])
	i.mu.Unlock()

	for _, fn := range fns {
		if err := (*fn)(ctx, req); err != nil {
			return err
		}
	}
	return nil
}
