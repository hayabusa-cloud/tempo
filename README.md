# tempo

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/tempo.svg)](https://pkg.go.dev/code.hybscloud.com/tempo)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/tempo/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/tempo)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Benchmarks](https://github.com/hayabusa-cloud/tempo/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/tempo/actions/workflows/benchmarks.yml)

**English** | [简体中文](README.zh-CN.md) | [Español](README.es.md) | [日本語](README.ja.md) | [Français](README.fr.md)

`tempo` models temporal contracts in Go.

## Overview

An application can report a request as complete while an I/O operation still needs a borrowed buffer. The owner can safely return the buffer only when the operation has finished using it.

In the [buffer example](#request-completion-and-buffer-return), the request and the loan each have their own *residual*, a Go value that captures what a contract still requires after each event.

`Both` pairs the two residuals. A single call to `Step` applies an event to both and returns a new state. `Observe` lets the caller inspect each result separately.

## Installation

`tempo` requires Go 1.27 or later and has no external dependencies.

```sh
go get code.hybscloud.com/tempo
```

## Request completion and buffer return

In [`ExampleBoth`](example_test.go), `request` and `loan` follow the same sequence of events. The first event, `cancel`, records a cancellation request. The next, `complete`, marks the request as finished while the buffer is still on loan.

```go
state := tempo.Both(request{Origin: origin, Deadline: deadline}, loan{})
state = state.Step(cancel)
state = state.Step(complete)
o := state.Observe()
fmt.Println(o.Left.Complete, o.Right.Returned) // true false

state = state.Step(settle)
state = state.Step(returnLoan)
o = state.Observe()
fmt.Println(o.Left.Complete, o.Right.Returned) // true true
```

Once `settle` signals that the operation has stopped using the buffer, the owner can return it and record the return with `returnLoan`. The request stays complete throughout. `Step` itself never releases a buffer.

### What the state must retain

Look at the state just before `settle` (`done`) and just after it (`settled`). In both, `Complete` is true and `Returned` is false. Since `Step` leaves its receiver unchanged, `ExampleProduct_Step` can try `returnLoan` in each state independently.

```go
state := tempo.Both(request{Origin: origin, Deadline: deadline}, loan{})
done := state.Step(cancel).Step(complete)
settled := done.Step(settle)

early := done.Step(returnLoan).Observe().Right
late := settled.Step(returnLoan).Observe().Right
fmt.Println(early.Rejected, early.Returned) // true false
fmt.Println(late.Rejected, late.Returned)   // false true
```

Only the second state accepts the return. The `loan` state therefore needs `Settled` even if the application displays only `Complete` and `Returned`.

More generally, two histories can share a state if they produce identical observations [now and after every sequence of events](docs/semantics.md#histories-and-canonical-state), including rejected attempts.

Run both examples from the repository root.

```sh
GOWORK=off go test -run '^Example(Both|Product_Step)$' -v .
```

## Defining a residual

Both `request` and `loan` implement [`Residual`](residual.go). To define your own, choose concrete types for the state `R`, events `E` and observations `O`. The state must be safe to copy.

```go
type Residual[R Residual[R, E, O], E, O any] interface {
	Observe() O
	Step(E) R
}
```

Your contract defines the initial state, the meaning of the zero value and how to handle invalid events. It also determines which events to admit, how deadlines work and when the contract ends.

`Step` and `Observe` must be total, deterministic and pure. Both must leave their inputs and all data reachable through them unchanged. Go cannot enforce these properties. Pass clock readings and other external facts in events so the result depends only on the inputs.

In the example, each component can handle an event using only its own state. That independence lets [`Both`](product.go) combine them into a `Product`. Its `Observe` method returns a `Pair` with the observations in `Left` and `Right`. Use `Parts` to retrieve the concrete states. If a transition needs both states, model them as a single residual.

## Integration

The [buffer loan](agents/model-events.md) illustrates the caller’s role. The I/O API determines when the buffer is safe to return. The caller matches events to operations and manages clocks, I/O, scheduling, cancellation and resource lifetimes. Copying a residual transfers no ownership.

The [in-memory write example](https://github.com/hayabusa-cloud/takt/blob/v0.3.0/write_session_example_test.go) shows how a caller uses two observations to make one decision. `Both` tracks whether the socket is writable and whether the peer permits the write. Before `takt` dispatches the pending `kont` operation, `cove.CheckSuspension` checks both conditions.

After buffering `"pi"` from `"ping"`, the writer receives `iox.ErrWouldBlock` and keeps the suspension and offset. By the time the socket is writable again, the peer has revoked permission. The writer waits for a new grant before buffering `"ng"`.

A protocol can also distinguish local progress from a peer’s response. A successful [`sess` send](https://github.com/hayabusa-cloud/sess/blob/v0.2.1/README.md#send-and-receive) queues a message. If the protocol requires an acknowledgment after processing, record its arrival as a separate event.

## Verification

```sh
GOWORK=off go test -timeout 120s -race ./...
```

See [repository checks](docs/verification.md) for the Go tests, TLA+ models, Lean proofs and certificates. The coverage badge applies to the root Go package.

## Cost

`Product` stores the concrete states without allocating dynamic storage of its own. Allocation and copying costs depend on the components, and generic calls may remain in the compiled code.

In a hot loop, you can use `Parts` to retrieve the concrete states, call `Step` on each directly and rebuild the product with `Both`. Preserve the event order and every observation point. See [concrete execution](docs/semantics.md#concrete-execution) for pointer escapes and additional benchmarks.

Compare the composed and direct versions under the same conditions.

```sh
GOWORK=off GOMAXPROCS=1 go test -timeout 120s -run '^$' -bench '^Benchmark(Direct|Product)$' -benchmem -benchtime=100ms -count=10 -cpu=1 .
```

The [benchmark workflow](.github/workflows/benchmarks.yml) publishes the environment and ten samples per workload in the job summary and artifact. Its badge indicates successful collection. The workflow sets no performance threshold.

## License

MIT. Copyright ©2026 Robin He and Hayabusa Cloud Co., Ltd. See [LICENSE](LICENSE).
