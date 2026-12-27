-- ©Robin He and Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
-- Use of this source code is governed by a MIT-style
-- license that can be found in the LICENSE file.

namespace Tempo

universe u v w

/-- A pure deterministic state transition with an explicit observation. -/
structure Model (S : Type u) (E : Type v) (O : Type w) where
  step : S → E → S
  observe : S → O

variable {S T U : Type u} {E : Type v} {O A B : Type w}

def run (m : Model S E O) (s : S) : List E → S
  | [] => s
  | e :: es => run m (m.step s e) es

@[simp] theorem run_nil (m : Model S E O) (s : S) : run m s [] = s := rfl

@[simp] theorem run_cons (m : Model S E O) (s : S) (e : E) (es : List E) :
    run m s (e :: es) = run m (m.step s e) es := rfl

theorem run_append (m : Model S E O) (s : S) (xs ys : List E) :
    run m s (xs ++ ys) = run m (run m s xs) ys := by
  induction xs generalizing s with
  | nil => rfl
  | cons e xs ih => exact ih (m.step s e)

/-- Equality of every future observation, including the current one. -/
def Equivalent (m : Model S E O) (s t : S) : Prop :=
  ∀ es, m.observe (run m s es) = m.observe (run m t es)

theorem equivalent_refl (m : Model S E O) (s : S) : Equivalent m s s :=
  fun _ => rfl

theorem equivalent_symm (m : Model S E O) {s t : S} (h : Equivalent m s t) :
    Equivalent m t s := fun es => (h es).symm

theorem equivalent_trans (m : Model S E O) {s t r : S}
    (h : Equivalent m s t) (k : Equivalent m t r) : Equivalent m s r :=
  fun es => (h es).trans (k es)

theorem equivalent_observe (m : Model S E O) {s t : S} (h : Equivalent m s t) :
    m.observe s = m.observe t := h []

theorem equivalent_step (m : Model S E O) {s t : S}
    (h : Equivalent m s t) (e : E) : Equivalent m (m.step s e) (m.step t e) :=
  fun es => h (e :: es)

/-- Every observation-preserving transition-closed relation preserves behavior. -/
theorem equivalent_of_closed (m : Model S E O) (rel : S → S → Prop)
    (obs : ∀ s t, rel s t → m.observe s = m.observe t)
    (next : ∀ s t, rel s t → ∀ e, rel (m.step s e) (m.step t e))
    {s t : S} (h : rel s t) : Equivalent m s t := by
  intro es
  induction es generalizing s t with
  | nil => exact obs s t h
  | cons e es ih => exact ih (next s t h e)

/-- An exact state mapping preserves observations and every transition. -/
structure Hom (m : Model S E O) (n : Model T E O) where
  map : S → T
  observe_map : ∀ s, n.observe (map s) = m.observe s
  step_map : ∀ s e, map (m.step s e) = n.step (map s) e

def Hom.identity (m : Model S E O) : Hom m m where
  map := id
  observe_map := fun _ => rfl
  step_map := fun _ _ => rfl

def Hom.comp {m : Model S E O} {n : Model T E O} {p : Model U E O}
    (g : Hom n p) (f : Hom m n) : Hom m p where
  map := g.map ∘ f.map
  observe_map := fun s => (g.observe_map (f.map s)).trans (f.observe_map s)
  step_map := fun s e =>
    (congrArg g.map (f.step_map s e)).trans (g.step_map (f.map s) e)

theorem Hom.run_map {m : Model S E O} {n : Model T E O}
    (f : Hom m n) (s : S) (es : List E) :
    f.map (run m s es) = run n (f.map s) es := by
  induction es generalizing s with
  | nil => rfl
  | cons e es ih =>
    exact (ih (m.step s e)).trans (congrArg (fun t => run n t es) (f.step_map s e))

theorem Hom.observes_run {m : Model S E O} {n : Model T E O}
    (f : Hom m n) (s : S) (es : List E) :
    n.observe (run n (f.map s) es) = m.observe (run m s es) := by
  rw [← f.run_map]
  exact f.observe_map _

/-- An exact summary cannot identify behaviorally distinguishable states. -/
theorem Hom.kernel_le_equivalent {m : Model S E O} {n : Model T E O}
    (f : Hom m n) {s t : S} (h : f.map s = f.map t) : Equivalent m s t := by
  intro es
  calc
    m.observe (run m s es) = n.observe (run n (f.map s) es) := (f.observes_run s es).symm
    _ = n.observe (run n (f.map t) es) := congrArg (fun x => n.observe (run n x es)) h
    _ = m.observe (run m t es) := f.observes_run t es

def behaviorSetoid (m : Model S E O) : Setoid S where
  r := Equivalent m
  iseqv := ⟨equivalent_refl m, equivalent_symm m, equivalent_trans m⟩

/-- The behavioral quotient carries well-defined observations and transitions. -/
def quotient (m : Model S E O) : Model (Quotient (behaviorSetoid m)) E O where
  observe := Quotient.lift m.observe (fun _ _ h => equivalent_observe m h)
  step := fun q e => Quotient.liftOn q
    (fun s => Quotient.mk (behaviorSetoid m) (m.step s e))
    (fun _ _ h => Quotient.sound (equivalent_step m h e))

def canonical (m : Model S E O) : Hom m (quotient m) where
  map := Quotient.mk (behaviorSetoid m)
  observe_map := fun _ => rfl
  step_map := fun _ _ => rfl

theorem canonical_exact (m : Model S E O) (s t : S) :
    (canonical m).map s = (canonical m).map t ↔ Equivalent m s t := by
  change Quotient.mk (behaviorSetoid m) s = Quotient.mk (behaviorSetoid m) t ↔ _
  exact ⟨fun h => Quotient.exact h, fun h => Quotient.sound h⟩

def product (left : Model S E A) (right : Model T E B) : Model (S × T) E (A × B) where
  step := fun s e => (left.step s.1 e, right.step s.2 e)
  observe := fun s => (left.observe s.1, right.observe s.2)

theorem run_product (left : Model S E A) (right : Model T E B)
    (s : S × T) (es : List E) :
    run (product left right) s es = (run left s.1 es, run right s.2 es) := by
  induction es generalizing s with
  | nil => rfl
  | cons e es ih => exact ih ((product left right).step s e)

theorem equivalent_product (left : Model S E A) (right : Model T E B)
    (s t : S × T) :
    Equivalent (product left right) s t ↔
      Equivalent left s.1 t.1 ∧ Equivalent right s.2 t.2 := by
  constructor
  · intro h
    constructor
    · intro es
      have he := h es
      rw [run_product, run_product] at he
      exact congrArg Prod.fst he
    · intro es
      have he := h es
      rw [run_product, run_product] at he
      exact congrArg Prod.snd he
  · intro ⟨hl, hr⟩ es
    rw [run_product, run_product]
    exact Prod.ext (hl es) (hr es)

/-- A predicate recurs beyond every finite prefix. -/
def InfinitelyOften (p : Nat → Prop) : Prop :=
  ∀ n, ∃ m, n ≤ m ∧ p m

/-- Removing a finite prefix does not change recurrence. -/
theorem infinitelyOften_shift (k : Nat) (p : Nat → Prop) :
    InfinitelyOften (fun n => p (k + n)) ↔ InfinitelyOften p := by
  constructor
  · intro h n
    obtain ⟨m, hm, hp⟩ := h n
    exact ⟨k + m, Nat.le_trans hm (Nat.le_add_left m k), hp⟩
  · intro h n
    obtain ⟨m, hm, hp⟩ := h (k + n)
    refine ⟨m - k, Nat.le_sub_of_add_le (by simpa only [Nat.add_comm] using hm), ?_⟩
    simpa only [Nat.add_sub_of_le (Nat.le_trans (Nat.le_add_right k n) hm)] using hp

/-- Continuous enablement from some point requires recurrent occurrences. -/
def WeakFair (enabled occurs : Nat → Prop) : Prop :=
  (∃ n, ∀ m, n ≤ m → enabled m) → InfinitelyOften occurs

theorem weakFair_iff (enabled occurs : Nat → Prop) :
    WeakFair enabled occurs ↔
      InfinitelyOften (fun n => ¬enabled n) ∨ InfinitelyOften occurs := by
  classical
  constructor
  · intro h
    by_cases he : ∃ n, ∀ m, n ≤ m → enabled m
    · exact Or.inr (h he)
    · left
      intro n
      exact Classical.byContradiction fun hn =>
        he ⟨n, fun m hm => Classical.byContradiction fun hne => hn ⟨m, hm, hne⟩⟩
  · intro h he
    cases h with
    | inl disabled =>
      obtain ⟨n, hen⟩ := he
      obtain ⟨m, hm, hneg⟩ := disabled n
      exact False.elim (hneg (hen m hm))
    | inr occurs => exact occurs

/-- Weak fairness depends only on the infinite suffix, not its finite stem. -/
theorem weakFair_shift (k : Nat) (enabled occurs : Nat → Prop) :
    WeakFair (fun n => enabled (k + n)) (fun n => occurs (k + n)) ↔
      WeakFair enabled occurs := by
  rw [weakFair_iff, weakFair_iff,
    infinitelyOften_shift k (fun n => ¬enabled n), infinitelyOften_shift k occurs]

theorem infinitelyOften_periodic (k : Nat) (hk : 0 < k) (p : Nat → Prop) :
    InfinitelyOften (fun n => p (n % k)) ↔ ∃ i, i < k ∧ p i := by
  constructor
  · intro h
    obtain ⟨m, _, hp⟩ := h 0
    exact ⟨m % k, Nat.mod_lt m hk, hp⟩
  · intro ⟨i, hi, hp⟩ n
    refine ⟨n * k + i,
      Nat.le_trans (Nat.le_mul_of_pos_right n hk) (Nat.le_add_right _ _), ?_⟩
    simpa only [Nat.mul_add_mod_self_right, Nat.mod_eq_of_lt hi] using hp

/-- A repeated cycle is weakly fair exactly when it contains a disabled phase
or a phase at which the nonstuttering action occurs. -/
theorem weakFair_periodic (k : Nat) (hk : 0 < k) (enabled occurs : Nat → Prop) :
    WeakFair (fun n => enabled (n % k)) (fun n => occurs (n % k)) ↔
      (∃ i, i < k ∧ ¬enabled i) ∨ (∃ i, i < k ∧ occurs i) := by
  rw [weakFair_iff, infinitelyOften_periodic k hk (fun i => ¬enabled i),
    infinitelyOften_periodic k hk occurs]

/-- State after a finite prefix of an infinite supplied event stream. -/
def trace (m : Model S E O) (s : S) (events : Nat → E) : Nat → S
  | 0 => s
  | n + 1 => m.step (trace m s events n) (events n)

theorem Hom.trace_map {m : Model S E O} {n : Model T E O}
    (f : Hom m n) (s : S) (events : Nat → E) (k : Nat) :
    f.map (trace m s events k) = trace n (f.map s) events k := by
  induction k with
  | zero => rfl
  | succ k ih => simp only [trace, f.step_map, ih]

theorem Hom.observes_trace {m : Model S E O} {n : Model T E O}
    (f : Hom m n) (s : S) (events : Nat → E) :
    (fun k => n.observe (trace n (f.map s) events k)) =
      (fun k => m.observe (trace m s events k)) := by
  funext k
  rw [← f.trace_map]
  exact f.observe_map _

theorem Hom.trace_property {m : Model S E O} {n : Model T E O}
    (f : Hom m n) (s : S) (events : Nat → E) (property : (Nat → O) → Prop) :
    property (fun k => n.observe (trace n (f.map s) events k)) ↔
      property (fun k => m.observe (trace m s events k)) := by
  rw [f.observes_trace]

theorem equivalent_trace (m : Model S E O) {s t : S} (h : Equivalent m s t)
    (events : Nat → E) :
    (fun k => m.observe (trace m s events k)) =
      (fun k => m.observe (trace m t events k)) := by
  have related : ∀ k, Equivalent m (trace m s events k) (trace m t events k) := by
    intro k
    induction k with
    | zero => exact h
    | succ k ih => exact equivalent_step m ih (events k)
  funext k
  exact equivalent_observe m (related k)

/-- Every trigger has a response at the same or a later position. -/
def Response (trigger goal : Nat → Prop) : Prop :=
  ∀ n, trigger n → ∃ k, n ≤ k ∧ goal k

/-- The same abstract execution witnesses all invocation obligations. -/
theorem response_of_refinement {Concrete Abstract Identity : Type}
    (admissibleC : Concrete → Prop) (admissibleA : Abstract → Prop)
    (admitC respondC : Concrete → Identity → Nat → Prop)
    (admitA respondA : Abstract → Identity → Nat → Prop)
    (realize : ∀ c, admissibleC c → ∃ a, admissibleA a ∧
      ∀ q n, admitC c q n → ∃ k, admitA a q k ∧
        ∀ l, k ≤ l → respondA a q l → ∃ m, n ≤ m ∧ respondC c q m)
    (live : ∀ a, admissibleA a → ∀ q, Response (admitA a q) (respondA a q)) :
    ∀ c, admissibleC c → ∀ q, Response (admitC c q) (respondC c q) := by
  intro c hc
  obtain ⟨a, ha, transport⟩ := realize c hc
  intro q n hn
  obtain ⟨k, hk, reflect⟩ := transport q n hn
  obtain ⟨l, hkl, hl⟩ := live a ha q k hk
  exact reflect l hkl hl

/-- A sequence that can only stay or descend eventually stays, even if the
order has incomparable elements or no finite bound on descent lengths. -/
theorem stabilizes_of_descent {P : Type u} {r : P → P → Prop} (wf : WellFounded r)
    (phase : Nat → P) (start : Nat)
    (step : ∀ n, start ≤ n → r (phase (n + 1)) (phase n) ∨ phase (n + 1) = phase n) :
    ∃ k, start ≤ k ∧ ∀ n, k ≤ n → phase n = phase k := by
  classical
  suffices ∀ i, start ≤ i → ∃ k, start ≤ k ∧ ∀ n, k ≤ n → phase n = phase k from
    this start (Nat.le_refl _)
  intro i
  induction i using (InvImage.wf phase wf).induction with
  | h i ih =>
    intro hi
    by_cases drop : ∃ j, start ≤ j ∧ r (phase j) (phase i)
    · obtain ⟨j, hj, lt⟩ := drop
      exact ih j lt hj
    refine ⟨i, hi, ?_⟩
    intro n hn
    induction hn with
    | refl => rfl
    | @step n hn eq =>
      rcases step n (Nat.le_trans hi hn) with lt | same
      · rw [eq] at lt
        exact False.elim (drop ⟨n + 1, Nat.le_trans hi hn.step, lt⟩)
      · exact same.trans eq

/-- Each phase names a weakly fair task. While a request waits, its task
is enabled. A change of phase or service must descend or answer the request. -/
theorem response_of_fair_descent {P : Type u} {r : P → P → Prop} (wf : WellFounded r)
    (pending goal : Nat → Prop) (phase : Nat → P) (enabled occurs : P → Nat → Prop)
    (fair : ∀ p, WeakFair (enabled p) (occurs p))
    (ready : ∀ n, pending n → ¬goal n → enabled (phase n) n)
    (step : ∀ n, pending n → ¬goal n → ¬goal (n + 1) →
      pending (n + 1) ∧ (r (phase (n + 1)) (phase n) ∨ phase (n + 1) = phase n) ∧
      (phase (n + 1) = phase n → ¬occurs (phase n) n)) :
    Response pending goal := by
  intro start hp
  apply Classical.byContradiction
  intro absent
  have miss (n) (hn : start ≤ n) : ¬goal n := fun g => absent ⟨n, hn, g⟩
  have stays (n) (hn : start ≤ n) : pending n := by
    induction hn with
    | refl => exact hp
    | @step n hn ih => exact (step n ih (miss n hn) (miss _ hn.step)).1
  have next (n) (hn : start ≤ n) := step n (stays n hn) (miss n hn) (miss _ hn.step)
  obtain ⟨k, hk, stable⟩ := stabilizes_of_descent wf phase start (fun n hn => (next n hn).2.1)
  obtain ⟨n, hn, hit⟩ := fair (phase k) ⟨k, fun n hn => by
    rw [← stable n hn]
    exact ready n (stays n (Nat.le_trans hk hn)) (miss n (Nat.le_trans hk hn))⟩ k
  rw [← stable n hn] at hit
  exact (next n (Nat.le_trans hk hn)).2.2 ((stable _ hn.step).trans (stable n hn).symm) hit

theorem response_of_weakFair (pending goal enabled occurs : Nat → Prop)
    (fair : WeakFair enabled occurs)
    (keep : ∀ n, pending n → ¬goal n → pending (n + 1))
    (available : ∀ n, pending n → ¬goal n → enabled n)
    (serve : ∀ n, pending n → ¬goal n → occurs n → goal (n + 1)) :
    Response pending goal := by
  exact response_of_fair_descent Nat.lt_wfRel.wf pending goal (fun _ => 0)
    (fun _ => enabled) (fun _ => occurs) (fun _ => fair) available
    fun n hp hg miss => ⟨keep n hp hg, Or.inr rfl, fun _ hit => miss (serve n hp hg hit)⟩

/-- A natural sequence with no increases eventually attains its least value. -/
theorem rank_stabilizes (rank : Nat → Nat) (step : ∀ n, rank (n + 1) ≤ rank n) :
    ∃ n, ∀ m, n ≤ m → rank m = rank n := by
  obtain ⟨k, _, stable⟩ := stabilizes_of_descent Nat.lt_wfRel.wf rank 0
    (fun n _ => Nat.lt_or_eq_of_le (step n))
  exact ⟨k, stable⟩

/-- Boolean traversal checks every state without building nested quantified proofs. -/
theorem of_checkFinite {n : Nat} (P : Fin n → Prop) [DecidablePred P]
    (checked : (List.finRange n).all (fun s => decide (P s)) = true) : ∀ s, P s :=
  fun s => of_decide_eq_true ((List.all_eq_true.mp checked) s (List.mem_finRange s))

/-- Exact finite graph data. Action numbers name weak-fairness obligations. -/
structure Graph (n : Nat) where
  edges : Fin n → List (Fin n × List Nat)
  enabled : Fin n → List Nat

def Graph.Next {n : Nat} (g : Graph n) (s t : Fin n) : Prop :=
  ∃ actions, (t, actions) ∈ g.edges s

def Graph.Occurs {n : Nat} (g : Graph n) (j : Nat) (s t : Fin n) : Prop :=
  ∃ actions, (t, actions) ∈ g.edges s ∧ j ∈ actions

def Graph.Path {n : Nat} (g : Graph n) (path : Nat → Fin n) : Prop :=
  ∀ k, g.Next (path k) (path (k + 1))

def Graph.Fair {n : Nat} (g : Graph n) (path : Nat → Fin n) : Prop :=
  ∀ j, WeakFair (fun k => j ∈ g.enabled (path k))
    (fun k => g.Occurs j (path k) (path (k + 1)))

/-- An avoiding region and a weak-fair task blocking each stable rank. -/
structure Certificate (n : Nat) where
  seed : Fin n → Bool
  goal : Fin n → Bool
  region : Fin n → Bool
  rank : Fin n → Nat
  blocker : Nat → Nat

def Certificate.Valid {n : Nat} (c : Certificate n) (g : Graph n) : Prop :=
  ∀ s,
    (c.seed s = true → c.goal s = false → c.region s = true) ∧
    (c.region s = true →
      c.blocker (c.rank s) ∈ g.enabled s ∧
      ∀ edge ∈ g.edges s, c.goal edge.1 = false →
        c.region edge.1 = true ∧ c.rank edge.1 ≤ c.rank s ∧
        (c.rank edge.1 = c.rank s → c.blocker (c.rank s) ∉ edge.2))

/-- Kernel-checkable finite certificates exclude every fair avoiding suffix. -/
theorem Certificate.sound {n : Nat} (c : Certificate n) (g : Graph n)
    (valid : c.Valid g) (path : Nat → Fin n) (steps : g.Path path) (fair : g.Fair path) :
    Response (fun k => c.seed (path k) = true) (fun k => c.goal (path k) = true) := by
  have live := response_of_fair_descent Nat.lt_wfRel.wf
    (fun k => c.region (path k) = true) (fun k => c.goal (path k) = true)
    (fun k => c.rank (path k))
    (fun r k => c.blocker r ∈ g.enabled (path k))
    (fun r k => g.Occurs (c.blocker r) (path k) (path (k + 1)))
    (fun r => fair (c.blocker r)) (fun _ inside _ => ((valid _).2 inside).1) (by
      intro k inside _ miss
      have next := ((valid _).2 inside).2
      obtain ⟨_, edge⟩ := steps k
      obtain ⟨stay, le, _⟩ := next _ edge (Bool.eq_false_iff.mpr miss)
      refine ⟨stay, Nat.lt_or_eq_of_le le, ?_⟩
      rintro eq ⟨_, other, hit⟩
      exact (next _ other (Bool.eq_false_iff.mpr miss)).2.2 eq hit)
  intro k seed
  by_cases done : c.goal (path k) = true
  · exact ⟨k, Nat.le_refl _, done⟩
  exact live k ((valid _).1 seed (Bool.eq_false_iff.mpr done))

/-- A round refines the previous partition using the previous successor classes. -/
def Depth (m : Model S E O) : Nat → S → S → Prop
  | 0, x, y => m.observe x = m.observe y
  | n + 1, x, y => Depth m n x y ∧ ∀ e, Depth m n (m.step x e) (m.step y e)

theorem depth_exact (m : Model S E O) (n : Nat) (x y : S) :
    Depth m n x y ↔ ∀ w : List E, w.length ≤ n →
      m.observe (run m x w) = m.observe (run m y w) := by
  induction n generalizing x y with
  | zero =>
    constructor
    · intro h w hw
      cases w with
      | nil => exact h
      | cons => simp at hw
    · intro h
      exact h [] (by simp)
  | succ n ih =>
    rw [Depth]
    constructor
    · rintro ⟨h, next⟩ w hw
      cases w with
      | nil => exact (ih x y).mp h [] (by simp)
      | cons e w => exact (ih _ _).mp (next e) w (by simpa using hw)
    · intro h
      exact ⟨(ih _ _).mpr fun w hw => h w (by omega),
        fun e => (ih _ _).mpr fun w hw => h (e :: w) (by simpa using hw)⟩

theorem stable_exact (m : Model S E O) (n : Nat)
    (stable : ∀ x y, Depth m n x y → Depth m (n + 1) x y) (x y : S) :
    Depth m n x y ↔ Equivalent m x y := by
  constructor
  · apply equivalent_of_closed m (Depth m n)
    · exact fun s t h => (depth_exact m n s t).mp h [] (by simp)
    · exact fun s t h => (stable s t h).2
  · exact fun h => (depth_exact m n x y).mpr fun w _ => h w

/-- For a first split after depth n the shortest witness has length n + 1. -/
theorem first_split (m : Model S E O) (n : Nat) (x y : S)
    (same : Depth m n x y) (split : ¬Depth m (n + 1) x y) :
    ∃ w : List E, w.length = n + 1 ∧ m.observe (run m x w) ≠ m.observe (run m y w) := by
  apply Classical.byContradiction
  intro absent
  apply split
  apply (depth_exact m _ _ _).mpr
  intro w hw
  by_cases short : w.length ≤ n
  · exact (depth_exact m n x y).mp same w short
  · exact Classical.byContradiction fun ne => absent ⟨w, by omega, ne⟩

/-- A visible letter is named by one representative raw event. -/
theorem projected_exact (m : Model S E O) (s : S) (view : E → Option E)
    (normal : ∀ e d, view e = some d → view d = some d) :
    (∀ x y : List E, x.filterMap view = y.filterMap view →
      m.observe (run m s x) = m.observe (run m s y)) ↔
    ∀ (w : List E) (e : E), Equivalent m (m.step (run m s w) e)
      (run m (run m s w) (view e).toList) := by
  constructor
  · intro h w e suffix
    have eq : ((w ++ [e]) ++ suffix).filterMap view =
        ((w ++ (view e).toList) ++ suffix).filterMap view := by
      cases he : view e with
      | none => simp [List.filterMap_append, he]
      | some d => simp [List.filterMap_append, he, normal e d he]
    simpa only [run_append, run_cons, run_nil] using h _ _ eq
  · intro localStep
    have norm (w pre : List E) : Equivalent m (run m (run m s pre) w)
        (run m (run m s pre) (w.filterMap view)) := by
      induction w generalizing pre with
      | nil => exact equivalent_refl _ _
      | cons e w ih =>
        intro suffix
        have rest := ih (pre ++ [e]) suffix
        rw [run_append, run_cons, run_nil] at rest
        have first := localStep pre e (w.filterMap view ++ suffix)
        rw [run_append, run_append] at first
        have word : (e :: w).filterMap view = (view e).toList ++ w.filterMap view := by
          cases he : view e <;> simp [he]
        rw [run_cons, word, run_append]
        exact rest.trans first
    intro x y h
    have hx := equivalent_observe m (norm x [])
    rw [h] at hx
    exact hx.trans (equivalent_observe m (norm y [])).symm

/-- Only pairs of classes reached by a common history occur in the product. -/
theorem product_reachable (left : Model S E A) (right : Model T E B)
    (s x : S) (t y : T) :
    (∃ w, Equivalent (product left right) (run (product left right) (s,t) w) (x,y)) ↔
    ∃ w, Equivalent left (run left s w) x ∧ Equivalent right (run right t w) y := by
  simp only [run_product, equivalent_product]

/-- Sufficient local words for reaching the full Cartesian product. -/
theorem independent_words (left : Model S E A) (right : Model T E B)
    (l r : E → E)
    (ls : ∀ s e, left.step s (l e) = left.step s e)
    (lt : ∀ t e, right.step t (l e) = t)
    (rs : ∀ s e, left.step s (r e) = s)
    (rt : ∀ t e, right.step t (r e) = right.step t e)
    (s : S) (t : T) (u v : List E) :
    run (product left right) (s,t) (u.map l ++ v.map r) = (run left s u, run right t v) := by
  induction u generalizing s with
  | cons e u ih =>
    simpa [product, ls, lt] using ih (left.step s e)
  | nil =>
    simp only [List.map_nil, List.nil_append, run_nil]
    induction v generalizing t with
    | nil => rfl
    | cons e v ih => simpa [product, rs, rt] using ih (right.step t e)


/-- The label update sees the current base only through the event signal. -/
def instrument {L : Type u} {H : Type w} (m : Model S E O) (base : S → B)
    (signal : B → E → H) (update : L → E → H → L) : Model (S × L) E (B × L) where
  observe p := (base p.1, p.2)
  step p e := (m.step p.1 e, update p.2 e (signal (base p.1) e))

/-- A decoder can recover the target answer after every input history. -/
def Decodes {L : Type u} {H : Type w} (m : Model S E O) (base : S → B)
    (signal : B → E → H) (update : L → E → H → L) (s : S) (l : L) : Prop :=
  ∃ decode : B → L → O, ∀ w : List E,
    let p := run (instrument m base signal update) (s, l) w
    decode (base p.1) p.2 = m.observe p.1

/-- A closed cover can have several labels per state. A base and label together
must determine one future behavior. -/
theorem auxiliary_exact {L : Type u} {H : Type w} (m : Model S E O) (base : S → B)
    (signal : B → E → H) (update : L → E → H → L) (s : S) (l : L)
    (closed : ∀ x y, base x = base y → ∀ e, base (m.step x e) = base (m.step y e)) :
    Decodes m base signal update s l ↔
    ∃ C : S → L → Prop, C s l ∧
      (∀ x a, C x a → ∀ e, C (m.step x e) (update a e (signal (base x) e))) ∧
      ∀ x y a, C x a → C y a → base x = base y → Equivalent m x y := by
  classical
  let p := instrument m base signal update
  constructor
  · rintro ⟨decode, ok⟩
    let C := fun x a => ∃ w, run p (s, l) w = (x, a)
    have next : ∀ x a, C x a → ∀ e, C (m.step x e) (update a e (signal (base x) e)) := by
      rintro x a ⟨w, h⟩ e
      exact ⟨w ++ [e], by rw [run_append, h]; rfl⟩
    have val (x a) (h : C x a) : decode (base x) a = m.observe x := by
      obtain ⟨w, hw⟩ := h
      have hw' := ok w
      change decode (base (run p (s, l) w).1) (run p (s, l) w).2 = m.observe (run p (s, l) w).1 at hw'
      rw [hw] at hw'
      exact hw'
    refine ⟨C, ⟨[], rfl⟩, next, ?_⟩
    intro x y a hx hy eq
    apply equivalent_of_closed m (fun i j => base i = base j ∧ ∃ z, C i z ∧ C j z) _ _ ⟨eq, a, hx, hy⟩
    · rintro i j ⟨e, z, hi, hj⟩
      rw [← val i z hi, ← val j z hj, e]
    · rintro i j ⟨h, z, hi, hj⟩ e
      exact ⟨closed i j h e, _, next i z hi e, by rw [h]; exact next j z hj e⟩
  · rintro ⟨C, init, step, sep⟩
    let choose := fun (b : B) (a : L) =>
      if h : ∃ x, C x a ∧ base x = b then m.observe h.choose else m.observe s
    have decode (x a) (hx : C x a) : choose (base x) a = m.observe x := by
      have h : ∃ y, C y a ∧ base y = base x := ⟨x, hx, rfl⟩
      dsimp [choose]
      rw [dite_eq_left h]
      exact equivalent_observe m (sep _ _ a h.choose_spec.1 hx h.choose_spec.2)
    have reach (q : S × L) (hq : C q.1 q.2) (w : List E) : C (run p q w).1 (run p q w).2 := by
      induction w generalizing q with
      | nil => exact hq
      | cons e w ih => exact ih (p.step q e) (step _ _ hq e)
    exact ⟨choose, fun w => decode _ _ (reach (s, l) init w)⟩

/-- With access to the old base, labels suffice exactly when they can
separate all distinct behaviors in each reachable fiber of the base. -/
theorem full_information_exact (L : Type u) (m : Model S E O) (base : S → B) (s : S)
    (closed : ∀ x y, base x = base y → ∀ e, base (m.step x e) = base (m.step y e)) :
    (∃ (l : L) (update : L → E → B → L), Decodes m base (fun b _ => b) update s l) ↔
    ∃ label : S → L, ∀ x y, (∃ u, run m s u = x) → (∃ v, run m s v = y) →
      base x = base y → label x = label y → Equivalent m x y := by
  classical
  let reach := fun x => ∃ w, run m s w = x
  constructor
  · rintro ⟨l, update, h⟩
    obtain ⟨C, init, step, sep⟩ := (auxiliary_exact _ _ _ _ _ _ closed).mp h
    have covered (x) (hx : reach x) : ∃ a, C x a := by
      obtain ⟨w, rfl⟩ := hx
      suffices ∀ y a, C y a → ∃ b, C (run m y w) b from this s l init
      induction w with
      | nil => exact fun y a hy => ⟨a, hy⟩
      | cons e w ih => exact fun y a hy => ih _ _ (step y a hy e)
    let label := fun x => if hx : reach x then (covered x hx).choose else l
    have good (x) (hx : reach x) : C x (label x) := by
      unfold label
      rw [dite_eq_left hx]
      exact (covered x hx).choose_spec
    refine ⟨label, ?_⟩
    intro x y hx hy eq same
    exact sep x y _ (good x hx) (same.symm ▸ good y hy) eq
  · rintro ⟨label, sep⟩
    let fiber := fun b a y => reach y ∧ base y = b ∧ label y = a
    let pick := fun b a => if h : ∃ y, fiber b a y then h.choose else s
    let update := fun a e b => label (m.step (pick b a) e)
    refine ⟨label s, update, (auxiliary_exact _ _ _ _ _ _ closed).mpr ?_⟩
    let C := fun x a => ∃ y, fiber (base x) a y ∧ Equivalent m x y
    have rep (x a) (h : C x a) :
        fiber (base x) a (pick (base x) a) ∧ Equivalent m x (pick (base x) a) := by
      obtain ⟨y, hy, he⟩ := h
      have ex : ∃ y, fiber (base x) a y := ⟨y, hy⟩
      unfold pick
      rw [dite_eq_left ex]
      have hz := ex.choose_spec
      exact ⟨hz, equivalent_trans m he (sep y _ hy.1 hz.1
        (hy.2.1.trans hz.2.1.symm) (hy.2.2.trans hz.2.2.symm))⟩
    refine ⟨C, ⟨s, ⟨⟨[], rfl⟩, rfl, rfl⟩, equivalent_refl m s⟩, ?_, ?_⟩
    · intro x a hx e
      obtain ⟨⟨⟨w, hw⟩, hb, _⟩, he⟩ := rep x a hx
      refine ⟨m.step (pick (base x) a) e, ⟨⟨w ++ [e], ?_⟩, closed _ _ hb e, rfl⟩,
        equivalent_step m he e⟩
      rw [run_append, hw]
      rfl
    · intro x y a hx hy eq
      have left := (rep x a hx).2
      rw [eq] at left
      exact equivalent_trans m left (equivalent_symm m (rep y a hy).2)

/-- For one persistent request a decreasing handoff rank eventually fixes
the responsible owner. Local weak fairness then supplies its response. -/
theorem response_of_ranked_handoff {Owner : Type} (pending goal : Nat → Prop)
    (owner : Nat → Owner) (rank : Nat → Nat) (enabled occurs : Owner → Nat → Prop)
    (fair : ∀ i, WeakFair (enabled i) (occurs i))
    (keep : ∀ n, pending n → ¬ goal n → pending (n + 1))
    (noninc : ∀ n, pending n → ¬ goal n → rank (n + 1) ≤ rank n)
    (moves : ∀ n, pending n → ¬ goal n → owner (n + 1) ≠ owner n → rank (n + 1) < rank n)
    (ready : ∀ n, pending n → ¬ goal n → enabled (owner n) n)
    (serve : ∀ n, pending n → ¬ goal n → occurs (owner n) n → goal (n + 1)) :
    Response pending goal := by
  apply response_of_fair_descent (InvImage.wf (Prod.fst : Nat × Owner → Nat) Nat.lt_wfRel.wf)
    pending goal (fun n => (rank n, owner n)) (fun p => enabled p.2) (fun p => occurs p.2)
    (fun p => fair p.2) ready
  intro n hp hg miss
  refine ⟨keep n hp hg, ?_, fun _ hit => miss (serve n hp hg hit)⟩
  rcases Nat.lt_or_eq_of_le (noninc n hp hg) with lt | eq
  · exact Or.inl lt
  by_cases same : owner (n + 1) = owner n
  · exact Or.inr (Prod.ext eq same)
  · exact Or.inl (moves n hp hg same)

end Tempo
