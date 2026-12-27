# Check a finite residual

From the repository root, run the [deadline example](testdata/deadline.json).

```sh
GOWORK=off go -C tools/check run -buildvcs=false . -residual testdata/deadline.json
```

The request expires on the third tick if still open. Completion preserves the expiry decision. The existing state records only completion. An extra observer with four labels needs a two-valued signal, such as whether the request is complete before this tick. With five labels it can use the raw events alone.

## Input

Give `-residual` one JSON file. Use a total deterministic table for the facts and attempts the owner can observe. Include rejected attempts, late events and resets if they can change an answer. To check just the minimum state, supply only `events` and `states`.

```json
{
  "events": ["settle", "return"],
  "states": [
    {"output": "held", "next": [1, 0]},
    {"output": "held", "next": [1, 2]},
    {"output": "returned", "next": [2, 2]}
  ],
  "base": [0, 0, 1]
}
```

State zero is initial. Event names are distinct nonempty strings. Each row gives a nonempty output string and one zero-based successor index per event, in order. The empty alphabet uses `[]`. All rows must be well formed, including unreachable ones. Unknown fields, duplicate keys and nulls are errors.

| Optional fields | Question |
|---|---|
| `base` | Does this proposed representation determine all future answers and its own next value? |
| `base` and `implementation` | Does this specific representation preserve the output and every step of an actual candidate table? |
| `base` and positive `labels` | How much extra information must each event carry for a separately updated observer with this many possible values? |
| `visible` | Do the answers depend only on the events visible here? |

`base` maps every source row to an integer, starting with zero for the initial row. Indices must be in range for `implementation` if present, otherwise for `states`. The candidate uses the same row format and events. `labels` defaults to zero, disabling synthesis. Use at most one of `implementation` and a positive label budget.

`visible` takes one string per event and excludes `base`. An empty name hides an event. Repeated names make events indistinguishable. This projection preserves order. To represent reordering, loss or reuse, include the possible delivery histories and identity checks in the input machine.

## Read a result

A completed check includes the reachable `states` count, the number of labeled `transitions` and a `residual` object. Its `classes` maps each source row to its behavioral class, with −1 for unreachable rows. The `quotient` is the smallest reachable table for exactly these observations and all future event sequences. Keep the original event order. Class numbers follow breadth-first discovery and start at zero.

The loan input above returns `violation`. The histories `[]` and `[0]` both map to zero and report `held`. Appending `[1]` to each reveals `held` versus `returned`. With `base` removed, the checker returns three classes. With `"visible": ["", "return"]` in place of `base`, it shows why the caller must learn about settlement.

- `separation` gives two raw event-index prefixes `left` and `right`, a shortest common distinguishing `suffix` for that pair and the two final `outputs`. An empty suffix means the answers already differ. The checker chooses the pair in discovery order. It minimizes the suffix for that pair.
- `mismatch` identifies an output or step that fails the supplied mapping. `history` includes the offending event for a step. Without a candidate, `other` supplies a second history that requires a different successor for the same base and event. This can happen even when the two successors have the same future answers.
- `width` counts the largest number of different target classes sharing one reachable base value. If the base has a deterministic update, this is the minimum number of extra values when the updater can also read that base. Number the target classes separately inside each base value. Width one allows installation from the base alone. A larger width cannot reconstruct forgotten history.
- `local` gives a table over visible events on success. A hidden letter must preserve the behavioral class. Letters with the same visible name must lead to the same class from every reachable state. These tests suffice because each raw history then has the behavior of its visible representatives.

## Read a synthesized observer

For a deterministic base and a positive label budget, `encoder.size` is the minimum signal alphabet size at that budget. Size one conveys no extra information. The observer starts at label zero. Use these sparse tables only on reachable inputs.

| Table row | Meaning |
|---|---|
| `emit` [base, event, signal] | The producer reads the old base and the event. |
| `update` [label, event, signal, nextLabel] | The observer steps without inspecting the base. |
| `decode` [base, label, class] | After both updates, read the output at this quotient index. |

A successful extension can include a separation explaining why the base alone fails. The same base and label must always identify one class. Several labels can represent that class. The search tries increasing signal sizes, renaming labels in order of first use and signals independently per event. It branches only at unspecified reachable instructions. A conflicting decoder entry rules out every extension of those choices. Sending the old base always suffices once the budget reaches `width`.

In the deadline example, four tick prefixes of an incomplete request already require four labels. With only raw events, the tick action on those four labels must saturate at the fourth. Three ticks then merge all labels, including those for on-time and late completions, which must remain distinguishable. A completion signal lets the observer stop counting. A fifth label can instead remember an on-time completion permanently.

## Limits and scope

The built command exits 0 for `ok`, 1 for `violation` and 2 for `not_checked`. An inconsistent mapping, insufficient label budget or insufficient visibility is a violation. Invalid input and exhausted limits are inconclusive. `go run` can wrap a nonzero exit status. Build the command to inspect its exit code directly.

The file limit is 1 MiB. The [default limits](README.md) apply to table rows (`-max-states`), entries in the successor matrix (`-max-transitions`) and alphabet size (`-max-values`). The state limit also bounds the reachable base and label pairs in each attempt. Each refinement column charges one step per source row. Every examined product transition across all search attempts charges one more against `-max-steps`. Synthesis can take exponential time.

The [Lean laws](../../proofs/README.md) concern the mathematical relations. The [command tests](residual_test.go) compare results with independent searches on small tables and replay reported programs. `-proof` and `-config` belong to the TLA+ mode. A table describes a supplied model. Its correspondence with the [Go implementation](../../observation_test.go), the delivery assumptions and the cost of producing a signal need separate evidence.
