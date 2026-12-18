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

Run `go test -run '^Example(Both|Product_Step)$' -v .` from the module root. The examples model both outcomes without touching a live buffer.
