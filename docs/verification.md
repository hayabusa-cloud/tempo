# Verification

Run [`./verify.sh`](../verify.sh) from a checkout that includes `tools/check`. It runs the same three phases as CI. Install Go 1.27 or later, Elan and a [Lean 4.35.x toolchain](../proofs/lean-version) first. The script installs nothing.

| Command | Checks |
|---|---|
| `./verify.sh go` | Race tests and vet for both Go modules, including the Go correspondence and observation checks below. |
| `./verify.sh tla` | The [finite checker](../tools/check/README.md) explores the [lifetime and service models](../spec/README.md) and replays four expected counterexamples. |
| `./verify.sh lean` | The [Lean library](../proofs/README.md) checks residual laws, fair descent and certificate soundness. The audit checks transitive axioms. |

To check individual graph exports in Lean, run `./verify.sh certificates`. It builds the library, checks selected positive models and rejects corrupted certificates. Use `./verify.sh all` to include these optional checks alongside the three phases above.

With `tempo_verify`, the [correspondence test](../correspondence_test.go) compares the initial state, event set and every reachable component transition in the [Go example](../example_test.go) with the [TLA+ lifetime model](../spec/Lifetime.tla). The [observation tests](../observation_test.go) enumerate the 324 reachable product states and all 2,268 labeled steps. They check the [compact Go state](../example_test.go), replay a rejected reduction, compare shared and independent events and test which notifications an owner can hide.

The [residual table checker](../tools/check/residual.md) runs offline. Its [tests](../tools/check/residual_test.go) compare the quotient and distinguishing lengths with a separate breadth-first search over pairs, enumerate small independent observers and replay synthesized tables. `TestDeadlineFixture` checks the [deadline table](../tools/check/testdata/deadline.json) against the reachable request transitions for ticks and completions. The checker is a separate Go module using only the standard library. Unsupported input and exhausted bounds return `not_checked`.

The Lean graph certificates apply to the TLA+ mode. They establish properties of the encoded graphs under the stated assumptions. The [correspondence to source](semantics.md#observation-and-execution) depends on tests and review.

The [CI workflow](../.github/workflows/ci.yml) runs these checks and collects coverage for the root Go package.
