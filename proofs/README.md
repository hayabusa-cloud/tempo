# Temporal Laws

This directory is an independent Lean project for [Lean 4.35.x](lean-version), with no external package dependencies. `Tempo.lean` defines the complete library; `Audit.lean` checks required theorem entry points and transitive axioms.

Requires Elan with an installed toolchain from this series:

```sh
cd proofs
./run.sh
```

The launcher selects the highest stable patch installed in Elan for the declared series and downloads nothing. Use `./run.sh lake env lean /absolute/path/Check.lean` for other proof checks. From the repository root, `./verify.sh lean` runs the same build.

Warnings are errors. The axiom check permits only `propext`, `Classical.choice`, and `Quot.sound`, rejects local axioms, and checks every theorem originating in the `Tempo` module, including generated declarations and declarations outside its namespace.

| Result | Statement |
|--------|-----------|
| `run_append` | Concatenated event histories compose sequentially |
| `equivalent_observe`, `equivalent_step` | Behavioral equality preserves present observations and every successor |
| `equivalent_of_closed` | Every observation-preserving transition-closed relation preserves behavior |
| `Hom.run_map`, `Hom.observes_run` | An exact state mapping preserves finite execution and its observations |
| `Hom.kernel_le_equivalent` | An exact summary identifies only behaviorally equivalent states |
| `canonical_exact` | Equality in the behavioral quotient is exactly behavioral equivalence |
| `depth_exact`, `stable_exact`, `first_split` | Depth n compares all suffixes through n. A stable round is exact. The first separating round gives the minimum distinguishing length. |
| `projected_exact` | Observations depend only on the visible history exactly when replacing each letter by its visible representative or omitting it preserves future behavior. |
| `run_product`, `equivalent_product` | Product execution and behavioral equality decompose componentwise |
| `product_reachable`, `independent_words` | A pair of classes is reachable exactly when both are reached by a common word. Independent replay suffices to reach every pair. |
| `auxiliary_exact` | With a deterministic base, a fixed signal and a fixed label update, a decoder exists exactly when a closed relation separates different behaviors at equal base and label. |
| `full_information_exact` | When the updater sees the old base, a label set suffices exactly when it can distinguish the reachable behaviors at each base value. |
| `weakFair_iff` | Weak fairness is recurrent disablement or recurrent action occurrence |
| `infinitelyOften_shift`, `weakFair_shift` | Removing a finite prefix preserves recurrence and weak fairness |
| `infinitelyOften_periodic`, `weakFair_periodic` | A positive-period repetition has recurrence and fairness exactly when its finite phases contain the required witnesses |
| `Hom.trace_map`, `Hom.observes_trace`, `Hom.trace_property`, `equivalent_trace` | Exact mappings and behavioral equivalence preserve observations over a supplied infinite event stream |
| `response_of_refinement` | One admissible abstract run per concrete run transports response for every invocation identity, with future-order correspondence |
| `stabilizes_of_descent`, `rank_stabilizes` | A sequence that stays put or descends in a well-founded relation is eventually constant. This includes nonincreasing natural ranks. |
| `response_of_fair_descent` | While a request waits, its phase enables a weakly fair task. Each unanswered step preserves the request and either descends or stays in phase without service. Every request then receives a response. |
| `response_of_weakFair`, `response_of_ranked_handoff` | Fixed service uses a constant phase. Handoff uses (rank, owner) ordered by rank alone. |
| `Certificate.sound` | An enabled blocking task at every stable rank excludes a fair goal-avoiding suffix |

The event alphabet and observation signature are fixed. The quotient need not have a finite or computable representation. A migration mapping preserves modeled behavior. Physical authority remains with its owner. These theorems prove the mathematical model, with the [Go correspondence](../docs/semantics.md) specified separately. The [finite search](../tools/check/residual.md), the implementation of witness reconstruction, actual service and compiler costs remain outside these proofs.

For a repeated cycle, `enabled` denotes existence of a nonstuttering action successor and `occurs` denotes a nonstuttering action edge. `weakFair_periodic` proves the checker's finite fairness witness criterion under that interpretation; `weakFair_shift` extends it past any finite stem. These laws do not verify parsing, state enumeration, SCC discovery, cycle construction, or their Go implementation.

`Certificate.sound` applies [fair descent](../docs/semantics.md#conditional-response) to any valid graph certificate. Each trigger outside the goal enters a region that persists until the goal. The rank is the phase. Its blocking task is enabled throughout that phase and absent from every edge that preserves the rank while avoiding the goal.

The default checks audit the general laws. For individual graph exports, `./verify.sh certificates` checks selected models and rejects missing-region, increasing-rank, disabled-task and added-axiom controls. Kernel reduction checks the finite conditions. Source hashes identify the inputs. Source-to-graph correspondence remains a separate obligation.
