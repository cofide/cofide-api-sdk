# Fake Connect: proposed design

## Problem

The fakes in `pkg/connect/client/` replace the real SDK clients, with one fake per service and version sharing state in
`FakeConnect`'s exported maps. With resources gaining v1beta1 APIs, this breaks down:

- **Versions drift apart.** Each version's fake copies the shared logic. The v1alpha1 trust zone fake didn't enforce
  unique names, or delete a trust zone's bundle and join tokens with it.
- **Storage changes break downstream tests**, which seed and inspect the maps directly.
- **Every method repeats copying, error codes and locking**, and some get it wrong: `GetCluster` reads without a lock.
- **The real clients never run in tests**, so fake-only behaviour goes unnoticed: the fakes return `[]` for an empty
  list, where the real client returns `nil`.

## Design

The fake mirrors Connect's layers. Tests use the real SDK clients, which call fake handlers over HTTP/2:

```
real SDK client (grpc-go)
  → httptest server
    → connect-go handler, one per version   that version's own rules, translation to the stored type
      → FakeConnect app layer               logic shared by all versions, locking
        → Table                             rows, unique constraints
```

- **`Table[T]`** stores one resource type by ID. It copies on every read and write, and enforces the unique keys of
  Connect's database, such as a trust zone's trust domain. Tests use `Seed` and `Snapshot` on it.
- **The app layer** is methods on `FakeConnect`, such as `CreateTrustZone`, working on the newest version. Each takes
  `Mu` itself, so handlers never lock. It holds the rules every version shares, as Connect's app layer and database
  do: required and output-only fields, references such as the organization existing, timestamps and cascading
  deletes. A handler calling two methods isn't atomic, so anything that must be atomic is a single method.
- **Handlers** implement the generated connect-go `...ServiceHandler` interfaces, as Connect's do. They check their
  own request and translate it, keeping only what is specific to their version, such as v1beta1's update mask. An
  older version's handler is mostly conversion.
- **Errors stay gRPC status errors** in the app layer and `Table`, so that fakes not yet converted can share them. An
  interceptor converts them to connect-go errors with the same code, since connect-go reports any other error as
  `Unknown`. Once every fake has converted, they could become connect-go errors.
- **Test-only state**, which Connect's API doesn't expose but tests inspect, such as `RejectedWorkloads`, lives in the
  app layer with accessors, like `Snapshot`.
- **`clientset.New(t, fakeConnect)`** serves all handlers on one test server, closed with `t.Cleanup`, and returns the
  real `ClientSet` connected to it.

### Layout

The handlers are the fake Connect's, not the client's, so they live with it rather than in the client tree:

```
pkg/connect/fake/                       FakeConnect, Table, app layer
pkg/connect/fake/server/                test server helper
pkg/connect/fake/fieldbehavior/         field behaviour helpers
pkg/connect/fake/<name>/<version>/      handlers, and the tests of the fake's behaviour
pkg/connect/fake/clientset/             clientset.New, returning a ClientSet connected to the handlers
pkg/connect/client/<name>/<version>/    the real clients
```

`clientset` is a separate package because it imports every handler package, which import `pkg/connect/fake`. A test
wanting one client takes it from the ClientSet, as in `clientset.New(t, fake).TrustZoneV1Beta1()`, so services need
no fake packages of their own.

### Why a real server

- **Streaming works** with no extra code.
- **Calls take the production path**, from a grpc-go client to a connect-go server, so metadata, deadlines and errors
  behave as they do against Connect.
- **The handlers can also back a standalone fake** for non-Go consumers.

The cost is that `New` takes a `testing.TB`, and calls go over loopback.

The helper uses `httptest.NewUnstartedServer` with unencrypted HTTP/2, which grpc-go needs, and fails the test if a
handler panics, rather than leaving the client with a transport error. Go 1.27's `httptest.NewTestServer` could replace
it, but needs the module, and so every importer, on 1.27, and its in-memory network only works with `*http.Client`,
which grpc-go doesn't use.

### Field behaviour from annotations

The new APIs' `google.api.field_behavior` annotations already describe much of what the fake does. Generic helpers apply
them with `protoreflect`, so the code keeps only rules the protos can't express, such as an organization existing:

| Annotation | Helper |
|---|---|
| `REQUIRED` | `fieldbehavior.CheckRequired`: `InvalidArgument` for an empty required field |
| `OUTPUT_ONLY` | `fieldbehavior.ClearOutputOnly`: ignore request values for server-set fields |
| `IMMUTABLE`, `...UpdateMask` | `fieldbehavior.ApplyUpdate`: update only selected, mutable fields |

`CheckRequired` checks only a message's own fields, since an update need not repeat a resource's immutable required
fields. A handler checks its request, and the app layer checks the resource once any update is applied.

The old APIs mostly lack these annotations, so their handlers keep their rules by hand. The fake must enforce the
annotations the way Connect does, ideally with the same library.

### Failure injection

Failures are injected at the RPC boundary, so they reach the client through the real protocol:

- **RPC failures:** an interceptor on every handler runs functions that tests register for a procedure. A function can
  fail some calls, sleep past a deadline, or block until released. Registrations are removed with `t.Cleanup`.

  ```go
  fake.Intercept(t, v1beta1connect.TrustZoneServiceCreateTrustZoneProcedure,
  	func(ctx context.Context, req connect.AnyRequest) error {
  		return connect.NewError(connect.CodeUnavailable, errors.New("injected"))
  	})
  ```

- **Transport failures:** `CloseClientConnections()` on the test server, or HTTP middleware, once a test needs them.

## Testing

The fakes' behaviour is tested in one place: through the real client, as downstream tests use it. The layers behind it
are internal, and logic moves from a handler into the app layer when a second version arrives, so tests at each layer
would duplicate each other and have to move with the code.

- **Shared behaviour is tested through the newest version.** An older version's tests cover only its translation and
  its own rules.
- **Generic infrastructure is tested directly:** `Table`, the field behaviour helpers, the test server helper and the
  failure interceptor.
- **The production clients keep their own tests**, which check requests against a test gRPC server.
- **Tests create state through the client** where they can, which is closest to real use. `Seed` is for state the API
  can't create, such as fixed IDs, or bundles that arrive through registration.

## Alternatives considered

- **Plain maps with shared helpers** keep the exported maps, which cause the breaking changes.
- **A generic store with validation and translation hooks:** both depend too much on each operation to share a shape.
- **Transactions with rollback** add a closure to every method, and an undo log no fake needs.
- **v1alpha1 fakes built on v1beta1 fakes** would be stricter than the real API, since Connect doesn't serve v1alpha1
  through v1beta1 logic.
- **In-process grpc-go servers**, which an earlier prototype tried, keep `New`'s signature, but need their
  own streaming support and don't match Connect's handlers.
- **Testing against real Connect instead of a fake:** Connect has no in-memory database to run with in tests.
- **A separate repo:** protos, clients and fakes change together.
- **Code generation or scaffolding:** reflection covers the annotations, and the rest varies too much by resource.
  The trust zone code serves as the template.
- **Generic standard methods**, implementing Create, Update and so on by reflection over request field names, would
  save about 15 lines per method at the cost of generics and naming conventions that fail only at run time. Handlers
  stay explicit, using the field behaviour helpers.

## Migration

Everything converts before more v1beta1 fakes are added, so downstream tests break once.

1. **Ship the v1beta1 trust zone client** with a stub fake (branch `trust-zone-v1beta1-client`).
2. **Pilot on trust zones**, both versions, to prove every part of the design. This is prototyped (see
   [Prototype](#prototype)).
3. **Convert the other 14 resources**, one PR each, maps to tables included. Behaviour stays the same, so the existing
   tests check each PR.
4. **Release once**, with migration notes. PRs merge to `main` as ready, but nothing is released half converted.
5. **Add v1beta1 fakes** as each API arrives.

Converting everything is about a week: 70 RPCs across 14 fakes.

## Adding a resource

This replaces the checklist in `AGENTS.md`, with trust zones as the example to copy.

1. **Proto** under `proto/cofide/<name>/<version>/`, with field behaviour annotations and an `...UpdateMask` message.
   Run `just proto-gen`.
2. **Client** in `pkg/connect/client/<name>/<version>/`, registered in `ClientSet`.
3. **Table** in `FakeConnect` for the newest version, with Connect's unique keys.
4. **Conversions**, unexported, in the older version's handler package, if an older version exists.
5. **App layer** methods for logic shared by all versions.
6. **Handlers** in `pkg/connect/fake/<name>/<version>/`, one per version. Delete the service's old fake client
   package, if it has one.
7. **Wiring:** register the handlers in `clientset.New`, and delete the service's fake client override there, so the
   embedded real `ClientSet` serves it.
8. **Tests**, as described in [Testing](#testing).

A resource with one version skips the app layer, until a second version arrives.

## Downstream impact

All in one release:

- `fakeclient.New` becomes `clientset.New` in `pkg/connect/fake/clientset`, taking a `testing.TB`, and
  `FakeConnect` moves to `pkg/connect/fake`.
- The per-service fake packages go: take a single client from `clientset.New` instead.
- `FakeConnect`'s maps are replaced by tables: use `Seed` and `Snapshot`.
- Empty lists are `nil`, as from the real client.
- Agent tests send metadata through the client, rather than setting incoming metadata.
- v1alpha1 fakes apply the rules Connect applies to every version: unique keys (`AlreadyExists`), required fields and
  existing references (`InvalidArgument`), server-set fields and timestamps. A v1alpha1 update no longer changes
  immutable fields.
- Other fake-only behaviour stops working.

## Prototype

Branch `fake-connect` converts trust zones, both versions, to this design. The existing fake tests pass against it
through the real clients, confirming that grpc-go clients work with connect-go handlers over unencrypted HTTP/2, with
error codes, metadata and deadlines intact. The field behaviour helpers replaced every hand-written field rule without
changing a test, since the trust zone annotations describe exactly those rules. With the shared rules in the app layer,
the handlers' Create and Update are a request check and one call each.

## Open questions

- How Connect enforces field behaviour annotations.
- Which downstream repos use the fakes, and how: map seeding, `RejectedWorkloads`, `WorkloadEvents` and the exported
  `FakeDataStore`. This decides the size of the migration notes, and which test-only hooks to keep.
