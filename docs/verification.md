# Verification

Run [`./verify.sh`](../verify.sh) from a checkout that includes `tools/check`. It runs all four phases below. The script uses Go 1.27 or later. For the Lean and certificate checks, install Elan and a [Lean 4.35.x toolchain](../proofs/lean-version) first. The script installs nothing.

| Command | Checks |
|---|---|
| `./verify.sh go` | Race tests and vet for both Go modules. With `tempo_verify`, the [correspondence test](../correspondence_test.go) compares the initial state, event set and every reachable component transition in the [Go example](../example_test.go) with the [TLA+ lifetime model](../spec/Lifetime.tla). |
| `./verify.sh tla` | The [finite checker](../tools/check/README.md) explores the [lifetime and service models](../spec/README.md) and replays four expected counterexamples. |
| `./verify.sh lean` | The [Lean library](../proofs/README.md) checks residual laws, conditional response, weak fairness and certificate soundness. The audit checks transitive axioms. |
| `./verify.sh certificates` | Run the Lean phase, check the positive graph certificates in the kernel and reject corrupted certificates. |

The checker is a separate Go module that uses only the standard library. It returns `not_checked` for unsupported constructs or exhausted bounds. The certificates establish properties of the encoded graphs under the stated assumptions. The [correspondence to source](semantics.md#observation-and-execution) depends on tests and review.

The [CI workflow](../.github/workflows/ci.yml) runs these checks and collects coverage for the root Go package.
