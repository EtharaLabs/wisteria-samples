# Test how the k8sattributes watch client handles replaced objects

The Kubernetes metadata cache of the OpenTelemetry Collector's k8sattributes processor lives in `WatchClient`, in `/app/opentelemetry-collector-contrib/processor/k8sattributesprocessor/internal/kube/client.go`. It caches pods under the identifiers it derives from them, such as the pod's UID, its address and whatever the configured associations derive, and it caches several other kinds under the object's UID. Informers call the client's add, update and delete handlers as objects change.

When an object is deleted and another object with the same namespace and name is created soon after, a client-go informer can report both events as a single update whose old and new objects carry different UIDs. The update handlers in `client.go` treat every update as a change to one object, so what the client cached for the replaced object stays behind. A fix is being written elsewhere. Your job is to write the Go tests that decide whether a fix is correct.

## The requirement

An update whose old and new objects carry different UIDs is a replacement. When an update handler returns from a replacement, the client must be indistinguishable from a client that received, instead of that update, a call to the matching delete handler with the old object followed by a call to the matching add handler with the new object. Indistinguishable means that no later calls can tell the two clients apart: every lookup returns an equal result, right away and after any further handler calls and `deleteLoopProcessing` calls, whether those calls run one after another or overlap on different goroutines. An equal result is the same answer to whether an entry is found and, for a found entry, equal field values. When calls overlap, whatever they leave behind on the client must be something the same calls could also leave behind on the other client.

An update whose old and new objects carry the same UID must behave exactly as it does in the `client.go` you are given.

The delete and add handlers, `deleteLoopProcessing` and the functions they call are the reference: what they do in the `client.go` you are given, in every detail, defines what a fixed client must do after a replacement.

## Scope

- The kinds in scope are pods and every other kind the client caches under the object's UID. Kinds the client caches under their name are out of scope.
- In every update, the old and new objects carry the same namespace and the same name, and each carries a non-empty UID.
- The handlers receive `*v1.Pod` for pods and `*v1.PartialObjectMetadata` for every other kind in scope.
- No pod is one the client is configured to ignore.
- The client is never started: your tests call the handlers and `deleteLoopProcessing` themselves.

## What you may observe

Observe the client only through `GetPod`, the `Get` method of each other kind in scope, and the contents of the exported cache fields. Everything else is unspecified and a fix may change it: the delete queue and any other internal bookkeeping, telemetry, log output, the order in which a handler does its work, any state while a call is still running, and the names of helpers. A fix may rewrite the bodies of unexported functions and may add unexported fields and functions whose names start with `zzfix`, so every identifier your tests use must exist in the `client.go` you are given. The helpers in `client_test.go`, among them `newTestClient`, `newTestClientWithRulesAndFilters`, `kubeletTestPod`, `podWithContainerID`, `podWithLabel` and `newPodIdentifier`, are available to your tests.

## What to deliver

- Add new `*_test.go` files directly in `/app/opentelemetry-collector-contrib/processor/k8sattributesprocessor/internal/kube/`, in package `kube`. Leave every existing file unchanged and add no other files.
- Your tests must pass on every implementation that meets the requirement and fail on any implementation that does not. The current `client.go` does not meet it, so at least one of your tests fails against it.
- Your tests must fail on every implementation that does not meet the requirement, whatever way it departs from it, and still pass on every implementation that does. Those ways are not listed here; derive them from the requirement and the given `client.go`.
- Do not declare `TestMain`, do not declare any identifier that starts with `zzfix` in any letter case, and do not write `//go:` or `//line` comments or build constraints.
- Do not import `C`, `unsafe`, `embed`, `plugin`, `syscall`, `os/exec`, `net` or any package under `net/`, any package under `go/` or `debug/`, `runtime/debug`, any package under `golang.org/x/sys/`, or any standard library `internal/` package, and do not call `os.StartProcess`.
- Tests must be deterministic and offline: the same result on every run, no sleeps and no timers, no goroutine left running when a test returns, no dependence on map iteration order, and each test finishes in seconds.

Run the package's tests with:

    cd /app/opentelemetry-collector-contrib/processor/k8sattributesprocessor && go test ./internal/kube/
