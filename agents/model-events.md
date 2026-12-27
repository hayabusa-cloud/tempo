# Choose what to remember

Start with a decision the caller must make. In the [buffer example](../example_test.go), when can the owner return the buffer?

| Last event in this sequence | What the owner knows | Next action |
|---|---|---|
| `cancel` | Cancellation was requested. | Keep tracking the operation. |
| `complete` | The request is complete. | Keep the buffer until the operation settles. |
| `settle` | The operation has stopped using the buffer. | Return the buffer, then record the successful return. |
| `returnLoan` | The loan has ended. | No further return is due. |

Try the same next event on two candidate states. Just before and just after `settle`, `Complete` is true and `Returned` is false. Only the second state accepts `returnLoan`. Keep `Settled` even if the application only displays the other two fields.

Two histories can share a state if they give the same observations [now and after every sequence of events](../docs/semantics.md#histories-and-canonical-state). Include delayed events and rejected attempts in that comparison. If identifiers can be reused, match late replies to the correct operation before stepping.

## Choosing a representation

| Decision | What to check |
|---|---|
| Drop a field | Try the same future events after two histories that the smaller state merges. A different answer rules out that merge. |
| Add a question | Check whether each deployed state determines the new answers for all continuations. Otherwise start tracking the missing distinction before the change or recover it from retained evidence. |
| Use `Both` | Each component must step using its own state and the same event. If one needs a fact held by the other, supply it on the event or use a single residual with both fields. |
| Hide a notification | Removing the notification must preserve every future answer. Silence alone never establishes physical settlement. |

The [compact example](../example_test.go) uses six states for four displayed answers. It retains completion and three loan phases. Displaying settlement also needs six states. Adding expiry to the original two answers needs eighteen in this bounded model. The [finite checker](../tools/check/residual.md) can show which histories require a distinction.

The [generation example](../example_test.go) reuses one slot after settlement. An elapsed tick leaves the new loan pending. A delayed duplicate for the previous generation changes nothing. Only a matching settlement permits release. Define how your owner handles reuse before a generation can wrap.

Run `go test -timeout 120s -run '^Example' -v .` from the module root. The examples model these decisions without touching a live buffer.
