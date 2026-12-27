# tempo

Use `tempo` with Go 1.27 or later when the next decision depends on earlier events. A [request can finish](README.md#request-completion-and-buffer-return) while an operation still holds a borrowed buffer.

Implement [`Residual`](residual.go) on a concrete, copyable state. Keep locks, live resources and one-shot resumptions with their owner. Define valid initial states, the meaning of the zero value and the effect of invalid events. Keep `Step` and `Observe` total, deterministic and pure, including through aliases.

- Match each event to its operation. Include clock readings and other external facts in events. Save the successor with `state = state.Step(event)` and use `state.Observe()` to decide what to do next.
- Use [`Both`](product.go) when each component can step independently on the same event. Use `Parts` to recover the concrete states.
- [Decide what to retain](agents/model-events.md) before reducing state. The caller owns I/O, scheduling, cancellation and resource release. Copying a state transfers no authority.

## Working with the stack

Choose the roles your operation needs. Keep each resource and pending action with one owner.

- [iox](https://code.hybscloud.com/iox) classifies the outcome after the caller accounts for any bytes transferred.
- [kont](https://code.hybscloud.com/kont) holds the computation suspended for a reply.
- [tempo](README.md) records what prior events imply for the next decision.
- [cove](https://code.hybscloud.com/cove) checks current requirements before the owner acts.
- [takt](https://code.hybscloud.com/takt) drives dispatch and routes completions.
- [sess](https://code.hybscloud.com/sess) describes the next valid exchange with a peer.

For complex tasks, use [Koto](https://code.hybscloud.com/Koto) to specify the design, prove essential properties and compile supported parts to Go.

## Check the model

From the module root, run `go test -timeout 120s -run '^Example' -v .`. Before dropping a field, [check the finite model](tools/check/residual.md) against the answers the caller needs. Measure [allocation and dispatch costs](README.md#cost) in your caller. See [verification](docs/verification.md) for repository checks.
