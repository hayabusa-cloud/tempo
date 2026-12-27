-- ©Robin He and Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
-- Use of this source code is governed by a MIT-style
-- license that can be found in the LICENSE file.

import Tempo
import Lean.Elab.BuiltinEvalCommand
import Lean.Util.CollectAxioms

open Lean Elab Command in
run_cmd do
  let env ← getEnv
  let required : Array Name := #[
    `Tempo.run_append, `Tempo.equivalent_observe, `Tempo.equivalent_step,
    `Tempo.equivalent_of_closed, `Tempo.Hom.run_map,
    `Tempo.Hom.observes_run, `Tempo.Hom.kernel_le_equivalent,
    `Tempo.canonical_exact, `Tempo.run_product, `Tempo.equivalent_product,
    `Tempo.weakFair_iff, `Tempo.infinitelyOften_shift, `Tempo.weakFair_shift,
    `Tempo.infinitelyOften_periodic, `Tempo.weakFair_periodic,
    `Tempo.Hom.trace_map, `Tempo.Hom.observes_trace, `Tempo.Hom.trace_property,
    `Tempo.equivalent_trace, `Tempo.response_of_refinement,
    `Tempo.stabilizes_of_descent, `Tempo.response_of_fair_descent,
    `Tempo.response_of_weakFair, `Tempo.rank_stabilizes, `Tempo.of_checkFinite,
    `Tempo.Certificate.sound,
    `Tempo.depth_exact, `Tempo.stable_exact, `Tempo.first_split,
    `Tempo.projected_exact, `Tempo.product_reachable, `Tempo.independent_words,
    `Tempo.auxiliary_exact, `Tempo.full_information_exact,
    `Tempo.response_of_ranked_handoff]
  for name in required do
    unless (env.find? name).any (fun info => info.isTheorem) do
      throwError "Required theorem is missing: {name}"
  let allowed : Array Name := #[`propext, `Classical.choice, `Quot.sound]
  let some idx := env.getModuleIdx? `Tempo
    | throwError "Missing Tempo module"
  let mut checked : Nat := 0
  for info in env.header.moduleData[idx]!.constants do
    let name := info.name
    if let .axiomInfo _ := info then
      throwError "Local axioms are not permitted: {name}"
    if info.isTheorem then
      let axioms ← collectAxioms name
      for axiomName in axioms do
        unless allowed.contains axiomName do
          throwError "Unapproved axiom {axiomName} in {name}"
      logInfo m!"{name}: {axioms}"
      checked := checked + 1
  if checked == 0 then
    throwError "No temporal theorems were checked"
  logInfo m!"Checked {checked} temporal theorems"
