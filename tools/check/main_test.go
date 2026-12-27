// ©Robin He and Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package main_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var executable string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "tempo-check-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	executable = filepath.Join(dir, "tempo-check")
	args := []string{"build", "-buildvcs=false", "-race", "-o", executable}
	if os.Getenv("TEMPO_CHECK_COVERDIR") != "" {
		args = append(args, "-cover", "-covermode=atomic")
	}
	args = append(args, ".")
	cmd := exec.Command("go", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type report struct {
	Residual            *analysisReport
	Status              string `json:"status"`
	States, Transitions int
	Complete            bool
	Checked             []string
	Error               string
	Proof               string
	Counterexample      *struct {
		Property, Kind string
		Stem, Cycle    []map[string]any
		Trigger        *int
	}
}

func invoke(t testing.TB, args ...string) report {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Env = append(os.Environ(), "GORACE=atexit_sleep_ms=0 halt_on_error=1")
	if dir := os.Getenv("TEMPO_CHECK_COVERDIR"); dir != "" {
		cmd.Env = append(cmd.Env, "GOCOVERDIR="+dir)
	}
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("checker %v: %v\n%s", args, ctx.Err(), out)
	}
	code := 0
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			code = exit.ExitCode()
		} else {
			t.Fatal(err)
		}
	}
	var r report
	dec := json.NewDecoder(bytes.NewReader(out))
	dec.UseNumber()
	if err := dec.Decode(&r); err != nil {
		t.Fatalf("invalid report: %v\n%s", err, out)
	}
	want := map[string]int{"ok": 0, "violation": 1, "not_checked": 2}
	expected, ok := want[r.Status]
	if !ok || code != expected {
		t.Fatalf("exit %d and status %s disagree: %s", code, r.Status, out)
	}
	return r
}

func model(t testing.TB, source, config string, flags ...string) report {
	t.Helper()
	dir := t.TempDir()
	tla := filepath.Join(dir, "Test.tla")
	cfg := filepath.Join(dir, "Test.cfg")
	if err := os.WriteFile(tla, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	return invoke(t, append(append([]string{"-config", cfg}, flags...), tla)...)
}

func scalar(body string) string {
	return "---- MODULE Test ----\nEXTENDS Integers\nVARIABLE x\nvars == <<x>>\n" + body + "\n====\n"
}

func TestLifetime(t *testing.T) {
	for _, tc := range []struct {
		name, status, property string
		states                 int
	}{
		{"Safety", "ok", "", 324}, {"Progress", "ok", "", 324}, {"Unsafe", "violation", "ReturnedAfterSettlement", 432}, {"Unfair", "violation", "EventuallyReturned", 324},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := invoke(t, "-config", "../../spec/"+tc.name+".cfg", "../../spec/Lifetime.tla")
			if r.Status != tc.status || r.States != tc.states || !r.Complete {
				t.Fatalf("unexpected report: %+v", r)
			}
			if tc.property != "" && (r.Counterexample == nil || r.Counterexample.Property != tc.property) {
				t.Fatalf("missing expected counterexample: %+v", r)
			}
			if tc.name == "Progress" && len(r.Checked) != 6 {
				t.Fatalf("not all checks ran: %+v", r)
			}
		})
	}
}

func TestSemanticBoundaries(t *testing.T) {
	for _, tc := range []struct{ name, body, check, status string }{
		{"exact integers", `Init == x = 9223372036854775808
Next == x' = x
Spec == Init /\ [][Next]_vars
P == x + 1 = 9223372036854775809`, "INVARIANT P", "ok"},
		{"grouped temporal comparison", `Init == x = 1
Next == x' = 0
Spec == Init /\ [][Next]_vars
P == <> (x = 1)`, "PROPERTY P", "ok"},
		{"negation membership precedence", `Init == x = TRUE
Next == UNCHANGED x
Spec == Init /\ [][Next]_vars
P == ~ x \in BOOLEAN`, "INVARIANT P", "violation"},
		{"explicit quantifier scope", `Init == x = 0
Next == UNCHANGED x
Spec == Init /\ [][Next]_vars
P == (\A item \in {} : TRUE) /\ FALSE`, "INVARIANT P", "violation"},
		{"adjacent membership name", `Numbers == {0}
Init == x = 0
Next == UNCHANGED x
Spec == Init /\ [][Next]_vars
P == x \inNumbers`, "INVARIANT P", "ok"},
		{"keyword prefixes remain names", `ACTIONSReady == TRUE
TEMPORALSReady == TRUE
Init == x = 0
Next == UNCHANGED x
Spec == Init /\ [][Next]_vars
P == ACTIONSReady /\ TEMPORALSReady`, "INVARIANT P", "ok"},
		{"separated minus tokens", `Init == x = 0
Next == UNCHANGED x
Spec == Init /\ [][Next]_vars
P == 1-(* separate tokens *)-2 = 3`, "INVARIANT P", "ok"},
		{"goal before bad cycle", `Init == x = 0
Next == (x = 0 /\ x' = 1) \/ (x = 1 /\ x' = 2)
Spec == Init /\ [][Next]_vars /\ WF_vars(Next)
P == <> (x = 1)`, "PROPERTY P", "ok"},
		{"multiple initial states", `Init == x \in {0,1}
Next == x' = 1
Spec == Init /\ [][Next]_vars /\ WF_vars(Next)
P == <> (x = 1)`, "PROPERTY P", "ok"},
		{"stuttering is not a fairness occurrence", `Init == x = 0
Next == x' = 1
Idle == UNCHANGED x
Spec == Init /\ [][Next]_vars /\ WF_vars(Idle)
P == <> (x = 1)`, "PROPERTY P", "violation"},
		{"guards precede assignments", `Init == x = [n |-> 0]
Next == (x' = x.missing /\ FALSE) \/ (UNCHANGED x)
Spec == Init /\ [][Next]_vars
P == x.n = 0`, "INVARIANT P", "ok"},
		{"false guard preserves type errors", `Init == x = 0
Next == FALSE /\ x /\ (x' = 0)
Spec == Init /\ [][Next]_vars
P == x = 0`, "INVARIANT P", "not_checked"},
		{"simultaneous record updates", `Init == x = [a |-> 0, b |-> 1]
Next == x' = [x EXCEPT !.a = x.b, !.b = x.a]
Spec == Init /\ [][Next]_vars
P == x.a + x.b = 1`, "INVARIANT P", "ok"},
		{"old nested field", `Init == x = [a |-> [n |-> 0]]
Next == x' = [x EXCEPT !.a.n = IF @ = 0 THEN 1 ELSE 0]
Spec == Init /\ [][Next]_vars
P == x.a.n \in {0,1}`, "INVARIANT P", "ok"},
		{"finite record enumeration", `Init == x \in [n : 0..1, b : BOOLEAN]
Next == UNCHANGED x
Spec == Init /\ [][Next]_vars
P == x.n \in Nat`, "INVARIANT P", "ok"},
		{"quantified predicate and LET", `Init == x = {1,2}
Next == UNCHANGED x
Spec == Init /\ [][Next]_vars
P == LET a == 1 b == a + 1 IN \A n \in x : n >= a /\ n <= b`, "INVARIANT P", "ok"},
		{"lexical operator parameters", `G(a) == a + 1
F(a) == G(a) * 2
a == 7
Init == x = F(2)
Next == UNCHANGED x
Spec == Init /\ [][Next]_vars
P == x = 6`, "INVARIANT P", "ok"},
		{"later declaration preserves local binding", `F == LET a == 1 IN a
a == 7
Init == x = F
Next == UNCHANGED x
Spec == Init /\ [][Next]_vars
P == x = 1`, "INVARIANT P", "ok"},
		{"record field postcondition", `Init == x = [n |-> 0]
Next == x' = [n |-> 1] /\ x'.n = 1
Spec == Init /\ [][Next]_vars
P == x.n \in {0,1}`, "INVARIANT P", "ok"},
		{"deadlock still stutters", `Init == x = 0
Next == FALSE
Spec == Init /\ [][Next]_vars
P == <> (x = 1)`, "PROPERTY P", "violation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := model(t, scalar(tc.body), "SPECIFICATION Spec\n"+tc.check)
			if r.Status != tc.status {
				t.Fatalf("got %+v, want %s", r, tc.status)
			}
			if r.Status == "violation" && (r.Counterexample == nil || r.Counterexample.Property != "P") {
				t.Fatalf("missing counterexample: %+v", r)
			}
		})
	}
}

func TestStringBinding(t *testing.T) {
	const source = `---- MODULE Test ----
VARIABLE String
Init == String = [STRING |-> TRUE]
Next == UNCHANGED String
Spec == Init /\ [][Next]_String
P == String.STRING
====`
	for _, tc := range []struct{ name, status string }{
		{"String", "ok"},
		{"STRING", "not_checked"},
	} {
		r := model(t, strings.ReplaceAll(source, "String", tc.name), "SPECIFICATION Spec\nINVARIANT P")
		if r.Status != tc.status {
			t.Errorf("VARIABLE %s: got %+v, want %s", tc.name, r, tc.status)
		}
	}
}

func TestInitialGuardBeforeVariable(t *testing.T) {
	const source = `---- MODULE Test ----
EXTENDS Integers
%s
VARIABLE x
Init == (Gate(0) /\ x = 1) \/ (Gate(1) /\ x = 0)
Next == UNCHANGED x
Spec == Init /\ [][Next]_x
P == x = 1
====`
	for _, guard := range []string{
		`Gate(x) == x = 0`,
		`Gate(x) == (x) \in {0}`,
		`Gate(n) == \E x \in {n} : x = 0`,
	} {
		r := model(t, fmt.Sprintf(source, guard), "SPECIFICATION Spec\nINVARIANT P")
		if r.Status != "ok" || r.States != 1 {
			t.Errorf("%s: want only x = 1, got %+v", guard, r)
		}
	}
}

func TestInitialGuardArguments(t *testing.T) {
	const source = `---- MODULE Test ----
EXTENDS Integers
Positive(n) == n > 0
One(x) == x = 1
VARIABLE x
Threshold(n) == 0
Above(limit) == x > limit
Conditional(n) == IF n > 0 THEN TRUE ELSE FALSE
Exists(n) == \E k \in {n} : k = 1
Disabled(n) == FALSE /\ n > 0
Candidates(lo, n) == x \in {lo, 1} /\ Positive(n)
Select(n) == Candidates(0, n + 0)
Init == %s
Next == UNCHANGED x
Spec == Init /\ [][Next]_x
P == x = 1
Q == x = 0
====`
	for _, init := range []string{
		`x \in {0,1} /\ Positive(x)`,
		`Positive(x) /\ x \in {0,1}`,
		`x \in {0,1} /\ One(x)`,
		`x \in {0,1} /\ Above(Threshold(x))`,
		`x \in {0,1} /\ Conditional(x)`,
		`Exists(x) /\ x \in {0,1}`,
		`(IF x = 1 THEN TRUE ELSE FALSE) /\ x \in {0,1}`,
		`x \in {0,1} /\ (\E k \in {x} : k = 1)`,
		`(FALSE /\ Positive(x)) \/ x = 1`,
		`Disabled(x) \/ x = 1`,
		`(IF FALSE THEN x > 0 ELSE FALSE) \/ x = 1`,
		`(\E k \in {} : x > k) \/ x = 1`,
		`\E k \in {1} : Candidates(0, x + k - 1)`,
		`Select(x)`,
	} {
		r := model(t, fmt.Sprintf(source, init), "SPECIFICATION Spec\nINVARIANT P")
		if r.Status != "ok" || !r.Complete || r.States != 1 || r.Transitions != 1 {
			t.Errorf("%s: want only x = 1 with a self-loop, got %+v", init, r)
		}
	}

	// Replay must recover the same initial state.
	r := model(t, fmt.Sprintf(source, `Candidates(0, x) /\ Exists(x)`), "SPECIFICATION Spec\nINVARIANT Q")
	c := r.Counterexample
	if r.Status != "violation" || c == nil || len(c.Stem) != 1 || c.Stem[0]["x"] != json.Number("1") {
		t.Fatalf("want initial counterexample x = 1, got %+v", r)
	}
}

func TestPostStateGuard(t *testing.T) {
	const source = `Init == x = 0
Post == IF x' = 1 THEN x = 0 ELSE FALSE
Next == %s
Spec == Init /\ [][Next]_vars /\ WF_vars(Next)
Live == <> (x = 1)
Zero == x = 0`
	for _, next := range []string{
		`x' \in {0,1,2} /\ Post`,
		`(IF x' = 1 THEN x = 0 ELSE FALSE) /\ x' \in {0,1,2}`,
		`x' \in {0,1,2} /\ (Post = TRUE)`,
	} {
		r := model(t, scalar(fmt.Sprintf(source, next)), "SPECIFICATION Spec\nPROPERTY Live")
		if r.Status != "ok" || !r.Complete || r.States != 2 || r.Transitions != 3 {
			t.Errorf("%s: want only 0 → 1 and stuttering, got %+v", next, r)
		}
	}

	r := model(t, scalar(fmt.Sprintf(source, `Post /\ x' \in {0,1,2}`)), "SPECIFICATION Spec\nINVARIANT Zero")
	c := r.Counterexample
	if r.Status != "violation" || c == nil || len(c.Stem) != 2 ||
		c.Stem[0]["x"] != json.Number("0") || c.Stem[1]["x"] != json.Number("1") {
		t.Fatalf("want replay of 0 → 1, got %+v", r)
	}
}

func TestInitialGuardUnusedArguments(t *testing.T) {
	const source = `Keep(n) == TRUE
Fixed(n) == x = 1
Both(n) == x \in {0,1}
Forward(n) == Fixed({n, FALSE})
Init == %s
Next == UNCHANGED x
Spec == Init /\ [][Next]_vars
P == x \in {0,1}`
	const config = "SPECIFICATION Spec\nINVARIANT P"
	r := model(t, scalar(fmt.Sprintf(source, `Both({x, 2})`)), config)
	if r.Status != "ok" || r.States != 2 {
		t.Fatalf("valid unused argument: %+v", r)
	}
	for _, init := range []string{
		`x = 1 /\ Keep({x, FALSE})`,
		`Keep(x = FALSE) /\ x = 1`,
		`Fixed({x, FALSE})`,
		`Both(IF x = 0 THEN {x} ELSE {x, FALSE})`,
		`Forward(x)`,
	} {
		t.Run(init, func(t *testing.T) {
			requireRejected(t, scalar(fmt.Sprintf(source, init)), config)
		})
	}
}

func TestRecordSetMembership(t *testing.T) {
	const spec = `Init == x = [a |-> 0, b |-> "hi"]
Next == UNCHANGED x
Spec == Init /\ [][Next]_vars
P == `
	for _, tc := range []struct{ name, predicate, status string }{
		{"member", `x \in [b : {"hi"}, a : {0}]`, "ok"},
		{"nonmember", `x \notin [a : {1}, b : {"hi"}]`, "ok"},
		{"different fields", `x \notin [b : {2}, c : {3}]`, "ok"},
		{"mismatch before error", `x \notin [a : {1}, b : {2}]`, "not_checked"},
		{"error before mismatch", `x \in [b : {2}, a : {1}]`, "not_checked"},
		{"nested mismatch", `[r |-> x] \notin [r : [a : {1}, b : {2}]]`, "not_checked"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := model(t, scalar(spec+tc.predicate), "SPECIFICATION Spec\nINVARIANT P")
			if r.Status != tc.status || tc.status == "not_checked" && !strings.Contains(r.Error, "cross-sort comparison") {
				t.Fatalf("got %+v, want %s", r, tc.status)
			}
		})
	}
}

func TestOperatorPrecedence(t *testing.T) {
	for _, tc := range []struct{ name, expression, directive, status string }{
		{"eventual comparison", `<> (x = 0)`, "PROPERTY", "ok"},
		{"always comparison", `[] (x = 0)`, "PROPERTY", "ok"},
		{"recurring comparison", `[]<> (x = 0)`, "PROPERTY", "ok"},
		{"temporal negation chain", `<>~ x = 1`, "PROPERTY", "ok"},
		{"temporal field selection", `<>[ok |-> TRUE].ok`, "PROPERTY", "ok"},
		{"temporal conditional", `<> IF TRUE THEN x = 0 ELSE FALSE`, "PROPERTY", "ok"},
		{"CASE arm separator", `CASE x = 0 -> TRUE [] OTHER -> FALSE`, "INVARIANT", "ok"},
		{"equivalence after implication", `FALSE => TRUE <=> FALSE`, "INVARIANT", "ok"},
		{"equivalence before implication", `FALSE <=> FALSE => TRUE`, "INVARIANT", "ok"},
		{"left associative subtraction", `10 - 3 - 2 = 5`, "INVARIANT", "ok"},
		{"grouped subtraction", `10 - (3 - 2) = 9`, "INVARIANT", "ok"},
		{"grouped negative factor", `1 * (-2) = -2`, "INVARIANT", "ok"},
		{"negated product", `-1 * 2 = -2`, "INVARIANT", "ok"},
		{"eventual comparison conflict", `<> x = 0`, "PROPERTY", "not_checked"},
		{"always comparison conflict", `[] x = 0`, "PROPERTY", "not_checked"},
		{"recurring comparison conflict", `[]<> x = 0`, "PROPERTY", "not_checked"},
		{"temporal prime conflict", `<> x'`, "PROPERTY", "not_checked"},
		{"unchanged comparison conflict", `UNCHANGED x = x`, "INVARIANT", "not_checked"},
		{"ungrouped negative factor", `1 * -2 = -2`, "INVARIANT", "not_checked"},
		{"mixed conjunction", `TRUE /\ FALSE \/ TRUE`, "INVARIANT", "not_checked"},
		{"mixed disjunction", `TRUE \/ FALSE /\ TRUE`, "INVARIANT", "not_checked"},
		{"chained implication", `TRUE => FALSE => TRUE`, "INVARIANT", "not_checked"},
		{"chained equivalence", `TRUE <=> FALSE <=> TRUE`, "INVARIANT", "not_checked"},
		{"chained comparison", `0 = 0 = TRUE`, "INVARIANT", "not_checked"},
		{"chained range", `0..1..2 = {0,1,2}`, "INVARIANT", "not_checked"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := scalar("Init == x = 0\nNext == UNCHANGED x\nSpec == Init /\\ [][Next]_vars\nP == " + tc.expression)
			r := model(t, source, "SPECIFICATION Spec\n"+tc.directive+" P")
			if r.Status != tc.status {
				t.Fatalf("unexpected precedence result: %+v", r)
			}
			if tc.status == "not_checked" && (r.Complete || !strings.Contains(r.Error, "precedence")) {
				t.Fatalf("expected a precedence conflict before exploration: %+v", r)
			}
		})
	}
}

func requireRejected(t *testing.T, source, config string, flags ...string) report {
	t.Helper()
	path := filepath.Join(t.TempDir(), "Check.lean")
	r := model(t, source, config, append(flags, "-proof", path)...)
	if r.Status != "not_checked" || r.Error == "" || r.Proof != "" {
		t.Fatalf("expected rejection, got %+v", r)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected no proof for rejected input, stat: %v", err)
	}
	return r
}

func TestTokenBoundaries(t *testing.T) {
	const prefix = "Init == x = -2\nNext == UNCHANGED x\nSpec == Init /\\ [][Next"
	const spec = prefix + "]_x\n"
	const config = "SPECIFICATION Spec\nINVARIANT P"
	for _, tc := range []struct{ name, body, cfg string }{
		{"left arrow", spec + "P == x<-1", config},
		{"equals less", spec + "P == <<x>>=<<-2>>", config},
		{"configuration arrow", "CONSTANT C\n" + spec + "P == C", config + "\nCONSTANT C = -2<-1"},
		{"configuration tuple", "CONSTANT C\n" + spec + "P == C = <<0>>", config + "\nCONSTANT C=<<0>>"},
		{"tuple suffix", spec + "Wrapped == <<x>>_Other == TRUE\nP == TRUE", config},
		{"record suffix", spec + "Wrapped == [thing |-> x]_Other == TRUE\nP == TRUE", config},
		{"split box", prefix + "] _x\nP == TRUE", config},
		{"comment in box", prefix + "](* gap *)_x\nP == TRUE", config},
		{"missing subscript", spec + "/\\ WF_ (Next)\nP == TRUE", config},
		{"two actions", spec + "/\\ WF_x(Next, Next)\nP == TRUE", config},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := requireRejected(t, scalar(tc.body), tc.cfg)
			if r.Complete || r.States != 0 {
				t.Fatalf("explored invalid input: %+v", r)
			}
		})
	}

	r := model(t, scalar(spec+`P == x< -1 /\ <<x>>=(* gap *)<<-2>>`), config)
	if r.Status != "ok" || !r.Complete {
		t.Fatalf("separated operators: %+v", r)
	}
	for _, gap := range []string{"", " ", "(* gap *)", "\n"} {
		source := scalar(fmt.Sprintf(`Init == x = 0
Next == x = 0 /\ x' = 1
Spec == Init /\ [][Next]_%[1]svars /\ WF_%[1]svars(Next)
P == <> (x = 1)`, gap))
		r := model(t, source, "SPECIFICATION Spec\nPROPERTY P")
		if r.Status != "ok" || !r.Complete || r.States != 2 || r.Transitions != 3 {
			t.Fatalf("subscript separator %q: %+v", gap, r)
		}
	}
}

func TestExceptPaths(t *testing.T) {
	const base = `Init == x = 0
Next == UNCHANGED x
Spec == Init /\ [][Next]_vars
R == [a |-> [b |-> 0, c |-> 1], ab |-> 2]
`
	const config = "SPECIFICATION Spec\nINVARIANT P"
	// Paths and replacements must stay paired even in reverse field order.
	valid := scalar(base + `Update == [R EXCEPT !.ab = @ + 3, !.a.c = @ + 2, !.a.b = @ + 1]
P == Update = [a |-> [b |-> 1, c |-> 3], ab |-> 5]`)
	if r := model(t, valid, config); r.Status != "ok" {
		t.Fatalf("disjoint paths: %+v", r)
	}
	for _, tc := range []struct{ name, body, config string }{
		{"unused duplicate", `Unused == [R EXCEPT !.a.b = 1, !.a.b = 2]
P == TRUE`, config},
		{"parent first", `P == IF x = 0 THEN TRUE ELSE [R EXCEPT !.a = R.a, !.ab = 0, !.a.b = 1] = R`, config},
		{"child first", `P == IF x = 0 THEN TRUE ELSE [R EXCEPT !.a.b = 1, !.a = R.a] = R`, config},
		{"configuration", "CONSTANT C\nP == C = 0", config + `
CONSTANT C = IF TRUE THEN 0 ELSE [[a |-> 0] EXCEPT !.a = 1, !.a = 2]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := requireRejected(t, scalar(base+tc.body), tc.config)
			if r.States != 0 || !strings.Contains(r.Error, "overlapping EXCEPT") {
				t.Fatalf("expected overlap rejection before exploration: %+v", r)
			}
		})
	}
}

func TestConfigKeywords(t *testing.T) {
	// Make each would-be directive resolve as a valid operator in the module.
	const body = `Init == x = 0
Next == UNCHANGED x
Spec == Init /\ [][Next]_vars
INVARIANT == Spec
CONSTRAINT == TRUE
Limit == x = 0
P == CONSTRAINT /\ Limit
VIEW == []P
VIEWPOINT == VIEW`
	const spec = "SPECIFICATION Spec\n"
	source := scalar(body)
	if r := model(t, source, spec+"INVARIANT P\nPROPERTY VIEWPOINT"); r.Status != "ok" || len(r.Checked) != 2 {
		t.Fatalf("legal module names or keyword prefix rejected: %+v", r)
	}
	for _, tc := range []struct{ name, config string }{
		{"before list", spec + "CONSTRAINT Limit\nINVARIANT P"},
		{"after invariant", spec + "INVARIANT P\nCONSTRAINT Limit"},
		{"after property", spec + "PROPERTY VIEWPOINT\nVIEW VIEWPOINT"},
		{"specification name", "SPECIFICATION INVARIANT\nINVARIANT P"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requireRejected(t, source, tc.config)
		})
	}
	t.Run("assignment target", func(t *testing.T) {
		requireRejected(t, scalar("CONSTANT ALIAS\n"+body), "CONSTANT ALIAS = 0\n"+spec+"INVARIANT P")
	})
}

func TestRejectedSpecifications(t *testing.T) {
	base := `Init == x = 0
Next == x' = 1
Spec == Init /\ [][Next]_vars
P == TRUE`
	for _, tc := range []struct{ name, old, next string }{
		{"unconstrained state", "Next == x' = 1", "Next == TRUE"},
		{"primed dependency", "Next == x' = 1", "Next == x' = x' + 1"},
		{"primed conditional assignment", "Next == x' = 1", "Set == x' = 1\nNext == x' = 1 /\\ (IF x' = 1 THEN Set ELSE FALSE)"},
		{"primed conditional unchanged", "Next == x' = 1", `Next == x' = 1 /\ (IF x' = 1 THEN TRUE ELSE UNCHANGED x)`},
		{"initial dependency", "Init == x = 0", "Init == x = x + 1"},
		{"initial dependency through parameter", "Init == x = 0", "Set(n) == x = n\nInit == x = 0 /\\ Set(x)"},
		{"initial dependency through unused argument", "Init == x = 0", "Threshold(n) == 0\nInit == x = Threshold(x)"},
		{"initial conditional assignment", "Init == x = 0", "Set == x = 0\nInit == x = 0 /\\ (IF x = 0 THEN Set ELSE FALSE)"},
		{"initial existential assignment", "Init == x = 0", `Init == x = 0 /\ (\E k \in {x} : x = k)`},
		{"infinite domain", "Init == x = 0", `Init == x \in Nat`},
		{"duplicate assignment", "Next == x' = 1", `Next == x' = 1 /\ x' = 1`},
		{"recursion", "Next == x' = 1", "Next == Next"},
		{"unused recursion", "P == TRUE", "Unused(y) == Unused(y)\nP == TRUE"},
		{"state argument in assumption", "P == TRUE", "Keep(y) == TRUE\nASSUME Keep(x)\nP == TRUE"},
		{"ambiguous CASE", "Next == x' = 1", "Next == x' = CASE TRUE -> 0 [] TRUE -> 1"},
		{"CASE without a branch", "Next == x' = 1", "Next == x' = CASE FALSE -> 0"},
		{"CASE only OTHER", "P == TRUE", "P == CASE OTHER -> TRUE"},
		{"unused misplaced OTHER", "P == TRUE", "Unused == CASE FALSE -> 0 [] OTHER -> 1 [] TRUE -> 2\nP == TRUE"},
		{"overlapping EXCEPT", "Next == x' = 1", "Next == x' = [[n |-> 0] EXCEPT !.n = 1, !.n = 2]"},
		{"cross-sort record equality", "P == TRUE", "P == [n |-> 0] = [n |-> FALSE]"},
		{"cross-sort set", "Init == x = 0", "Init == x = {0, FALSE}"},
		{"false assumption", "Init == x = 0", "ASSUME FALSE\nInit == x = 0"},
		{"unknown operator", "Next == x' = 1", "Next == Missing"},
		{"fairness outside Next", `[][Next]_vars`, `[][Next]_vars /\ WF_vars(x' = 2)`},
		{"strong fairness", `[][Next]_vars`, `[][Next]_vars /\ SF_vars(Next)`},
		{"mixed Boolean syntax", "P == TRUE", `P == TRUE /\ FALSE \/ TRUE`},
		{"Boolean list scope", "P == TRUE", "P == /\\ \\A item \\in {} : TRUE\n     /\\ FALSE"},
		{"Boolean list", "P == TRUE", `P == /\ TRUE`},
		{"disjunction list", "P == TRUE", `P == \/ TRUE`},
		{"intersection token", "P == TRUE", "tersect == {0}\nP == x \\intersect"},
		{"temporal universal token", "P == TRUE", `P == \AA \in {} : FALSE`},
		{"temporal existential token", "P == TRUE", `P == \EE \in {0} : E = 0`},
		{"double minus token", "P == TRUE", "P == 1--2 = 3"},
		{"numeric identifier suffix", "Init == x = 0", "Init == x = 0Tail == TRUE"},
		{"numeric underscore suffix", "Init == x = 0", "Init == x = 0_Tail == TRUE"},
		{"unknown standard module", "EXTENDS Integers", "EXTENDS FiniteSets"},
		{"missing standard import", "EXTENDS Integers", ""},
		{"chained implication", "P == TRUE", "P == TRUE => FALSE => TRUE"},
		{"duplicate parameter", "P == TRUE", "F(a,a) == a\nP == TRUE"},
		{"parameter shadows state", "P == TRUE", "F(x) == x\nP == TRUE"},
		{"parameter shadows operator", "P == TRUE", "F(Init) == Init\nP == TRUE"},
		{"LET shadows operator", "P == TRUE", "P == LET Init == TRUE IN Init"},
		{"LET shadows outer local", "P == TRUE", "P == LET a == TRUE IN LET a == FALSE IN a"},
		{"quantifier shadows state", "P == TRUE", `P == \A x \in {0} : x = 0`},
		{"quantifier shadows parameter", "P == TRUE", "F(a) == \\A a \\in {0} : a = 0\nP == TRUE"},
		{"parameter shadows import", "P == TRUE", "F(Nat) == Nat\nP == TRUE"},
		{"value applied as operator", "P == TRUE", "F(a) == a(1)\nP == TRUE"},
		{"empty parameter list", "P == TRUE", "P() == TRUE"},
		{"empty argument list", "P == TRUE", "P == Init()"},
		{"reserved declaration", "P == TRUE", "AXIOM == TRUE\nP == TRUE"},
		{"reserved proof word", "P == TRUE", "PROOF == TRUE\nP == TRUE"},
		{"reserved action alias", "P == TRUE", "ACTIONS == TRUE\nP == TRUE"},
		{"reserved temporal alias", "P == TRUE", "TEMPORALS == TRUE\nP == TRUE"},
		{"identifier without a letter", "P == TRUE", "___ == TRUE\nP == TRUE"},
		{"predefined STRING", "P == TRUE", "STRING == TRUE\nP == TRUE"},
		{"predefined local", "P == TRUE", "P == LET STRING == TRUE IN STRING"},
		{"unused unknown operator", "P == TRUE", "Unused == Missing\nP == TRUE"},
		{"unused temporal action", "P == TRUE", "Unused == <>(x' = 0)\nP == TRUE"},
		{"forward operator reference", "P == TRUE", "A == B\nB == TRUE\nP == TRUE"},
		{"forward action subscript", "_vars", "_later\nlater == vars"},
		{"unused unknown subscript", "P == TRUE", "Unused == [][Next]_ghost\nP == TRUE"},
		{"unused nonvariable subscript", "P == TRUE", "Unused == [][Next]_Init\nP == TRUE"},
		{"unused duplicate field", "P == TRUE", "Unused == [a |-> 1, a |-> 2]\nP == TRUE"},
		{"state sort change", "Next == x' = 1", "Next == x' = TRUE"},
		{"old value outside update", "P == TRUE", "P == @ = 0"},
		{"shadowed variable tuple", "Next == x' = 1", "A(vars) == UNCHANGED vars\nNext == A(0)"},
		{"incomplete variable subscript", "vars == <<x>>", "vars == <<>>"},
		{"repeated variable subscript", "vars == <<x>>", "vars == <<x,x>>"},
		{"nested temporal property", "P == TRUE", "P == <>[] (x = 1)"},
		{"trailer is not ignored", "====", "====\nBogus == TRUE"},
		{"duplicate module", "====", "---- MODULE Second ----\n===="},
		{"empty initial set", "Init == x = 0", `Init == x \in {}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := scalar(base)
			if tc.name == "missing standard import" {
				source = strings.ReplaceAll(source, "Next == x' = 1", "Next == x' = x + 1")
			}
			source = strings.Replace(source, tc.old, tc.next, 1)
			requireRejected(t, source, "SPECIFICATION Spec\nINVARIANT P")
		})
	}
	for _, cfg := range []string{"SPECIFICATION Spec", "SPECIFICATION Spec\nPROPERTY P"} {
		requireRejected(t, scalar(base), cfg)
	}
	for _, extra := range [][]string{{"-max-states", "1"}, {"-max-transitions", "1"}, {"-max-values", "0"}, {"-max-steps", "1"}, {"-unknown"}} {
		if r := model(t, scalar(base), "SPECIFICATION Spec\nINVARIANT P", extra...); r.Status != "not_checked" {
			t.Fatalf("limit or option accepted: %+v", r)
		}
	}
	for _, source := range []string{"", "(* ---- MODULE Fake ---- *)\n====", "---- MODULE Bad ----\n(* unclosed", scalar("Init == x = (\n")} {
		if r := model(t, source, "SPECIFICATION Spec\nINVARIANT P"); r.Status != "not_checked" {
			t.Fatalf("malformed syntax accepted: %+v", r)
		}
	}
}

func TestSpecificationDepth(t *testing.T) {
	const config = "SPECIFICATION Spec\nINVARIANT P"
	// Moving fairness into the middle of the chain must preserve its depth.
	for _, split := range []int{0, 63} {
		t.Run(fmt.Sprintf("fairness_at_%d", split), func(t *testing.T) {
			var b strings.Builder
			fmt.Fprintln(&b, `Init == x = 0
Next == UNCHANGED x
P == x = 0`)
			for i := 0; i < 128; i++ {
				body := `Init /\ [][Next]_vars`
				if i > 0 {
					body = fmt.Sprintf("Layer%d", i-1)
				}
				if i == split {
					body += ` /\ WF_vars(Next)`
				}
				fmt.Fprintf(&b, "Layer%d == %s\n", i, body)
			}
			// Spec and Layer126 through Layer0 use exactly 128 definitions.
			if r := model(t, scalar(b.String()+"Spec == Layer126"), config); r.Status != "ok" {
				t.Fatalf("depth 128: %+v", r)
			}
			requireRejected(t, scalar(b.String()+"Spec == Layer127"), config)
		})
	}
}

func TestTemporalAliasDepth(t *testing.T) {
	const config = "SPECIFICATION Spec\nPROPERTY Live"
	var b strings.Builder
	fmt.Fprintln(&b, `Init == x = 0
Next == UNCHANGED x
Base == Init /\ [][Next]_vars
Fair0 == WF_vars(Next)
Goal0 == <> (x = 0)`)
	for i := 1; i < 128; i++ {
		fmt.Fprintf(&b, "Fair%d == Fair%d\nGoal%d == Goal%d\n", i, i-1, i, i-1)
	}
	source := func(fair, goal int) string {
		return scalar(b.String() + fmt.Sprintf(`Spec == Base /\ Fair%d
Live == [](TRUE => Goal%d)`, fair, goal))
	}
	// Expanding Base must not spend any of the depth available to Fair.
	if r := model(t, source(126, 126), config); r.Status != "ok" {
		t.Fatalf("depth 128 on both paths: %+v", r)
	}
	requireRejected(t, source(127, 126), config)
	requireRejected(t, source(126, 127), config)
}

func TestStatePredicateDepth(t *testing.T) {
	var b strings.Builder
	fmt.Fprintln(&b, `Init == x = 0
Next == UNCHANGED x
Spec == Init /\ [][Next]_vars
P0 == x = 0`)
	for i := 1; i < 128; i++ {
		fmt.Fprintf(&b, "P%d == P%d\n", i, i-1)
	}
	// Whole adds a call even though its body ends the chain of simple aliases.
	source := scalar(b.String() + `Whole == P127 /\ TRUE
Always == []P127
Eventually == <>P127
Recurrent == []<>P127
Response == [](P127 => <>P127)
DeepAlways == []Whole
DeepEventually == <>Whole`)
	const spec = "SPECIFICATION Spec\n"
	t.Run("at limit", func(t *testing.T) {
		r := model(t, source, spec+"INVARIANT P127\nPROPERTIES Always Eventually Recurrent Response")
		if r.Status != "ok" || len(r.Checked) != 5 {
			t.Fatalf("depth 128: %+v", r)
		}
	})
	for _, check := range []string{"INVARIANT Whole", "PROPERTY DeepAlways", "PROPERTY DeepEventually"} {
		t.Run(check, func(t *testing.T) {
			r := requireRejected(t, source, spec+check)
			if !strings.Contains(r.Error, "depth exceeds 128") {
				t.Fatalf("expected the depth limit: %+v", r)
			}
		})
	}
}

func predicateChain() string {
	var b strings.Builder
	fmt.Fprintln(&b, "P0(y) == x = y")
	for i := 1; i <= 128; i++ {
		fmt.Fprintf(&b, "P%d(y) == P%d(y)\n", i, i-1)
	}
	return b.String()
}

func TestParameterizedCallDepth(t *testing.T) {
	base := `Spec == (x = 0) /\ [][UNCHANGED x]_vars
` + predicateChain()
	const config = "SPECIFICATION Spec\nPROPERTY Live"
	for _, order := range []string{"Unused == P10(0)\n%s", "%s\nUnused == P10(0)"} {
		// A prior call with a constant argument must not affect admission.
		source := func(live string) string {
			return scalar(base + fmt.Sprintf(order, "Live == []"+live))
		}
		if r := model(t, source("P127(0)"), config); r.Status != "ok" {
			t.Errorf("%q at depth 128: %+v", order, r)
		}
		if r := model(t, source("P127(1)"), config); r.Status != "violation" || r.Counterexample == nil {
			t.Errorf("%q missing counterexample: %+v", order, r)
		}
		r := requireRejected(t, source("P128(0)"), config)
		if !strings.Contains(r.Error, "depth exceeds 128") {
			t.Errorf("%q at depth 129: %+v", order, r)
		}
	}
}

func TestGuardLimits(t *testing.T) {
	const config = "SPECIFICATION Spec\nINVARIANT P"
	base := predicateChain() + `Init == x = 0
P == x = 0
Next == `
	source := func(guards string) string {
		return scalar(base + guards + ` /\ (x' = 0)
Spec == Init /\ [][Next]_vars`)
	}
	for _, tc := range []struct{ at, over, want string }{
		{`x \in 0..2`, `x \in 0..3`, "range enumeration bound exceeded"},
		// Next counts as one call before the predicate chain.
		{"P126(0) = TRUE", "P127(0) = TRUE", "depth exceeds 128"},
	} {
		if r := model(t, source(tc.at+` /\ x = 1`), config, "-max-values", "3"); r.Status != "ok" || !r.Complete {
			t.Errorf("%s at limit: %+v", tc.at, r)
		}
		for _, guards := range []string{tc.over + ` /\ x = 1`, `x = 1 /\ ` + tc.over} {
			t.Run(guards, func(t *testing.T) {
				r := requireRejected(t, source(guards), config, "-max-values", "3")
				if r.Complete || !strings.Contains(r.Error, tc.want) {
					t.Fatalf("expected %q: %+v", tc.want, r)
				}
			})
		}
	}
}

func TestFiniteLimitsAreNotConstraints(t *testing.T) {
	for _, value := range []string{
		`[a : 0..3, b : 0..3]`,
		`<<[a : 0..3, b : 0..3]>>`,
		`[nested |-> [a : 0..3, b : 0..3]]`,
	} {
		source := scalar("Init == x = " + value + "\nNext == FALSE\nSpec == Init /\\ [][Next]_vars\nP == TRUE")
		if r := model(t, source, "SPECIFICATION Spec\nINVARIANT P", "-max-values", "16"); r.Status != "not_checked" || r.Complete {
			t.Fatalf("materialized value exceeded its bound: %+v", r)
		}
	}
	exact := scalar("Init == x = [a : 0..3, b : 0..3]\nNext == FALSE\nSpec == Init /\\ [][Next]_vars\nP == TRUE")
	for _, tc := range []struct {
		limit, status string
	}{{"48", "not_checked"}, {"49", "ok"}} {
		if r := model(t, exact, "SPECIFICATION Spec\nINVARIANT P", "-max-values", tc.limit); r.Status != tc.status {
			t.Fatalf("materialized size boundary %s: %+v", tc.limit, r)
		}
	}
	changing := scalar(`Init == x = {}
Next == (x' = {0}) \/ (x' = {TRUE})
Spec == Init /\ [][Next]_vars
P == TRUE`)
	if r := model(t, changing, "SPECIFICATION Spec\nINVARIANT P"); r.Status != "not_checked" {
		t.Fatalf("nested sort change was accepted: %+v", r)
	}
	source := scalar(`Init == x = 0
Next == x' = x + 1
Spec == Init /\ [][Next]_vars
P == x < 2`)
	r := model(t, source, "SPECIFICATION Spec\nINVARIANT P", "-max-states", "10")
	if r.Status != "not_checked" || r.Complete || r.States != 10 {
		t.Fatalf("invariant or bound pruned exploration: %+v", r)
	}
	source = scalar(`Init == x \in 0..10
Next == UNCHANGED x
Spec == Init /\ [][Next]_vars
P == TRUE`)
	if r := model(t, source, "SPECIFICATION Spec\nINVARIANT P", "-max-values", "3"); r.Status != "not_checked" {
		t.Fatalf("enumeration was truncated: %+v", r)
	}
	source = scalar("Init == x = 0\nNext == UNCHANGED x\nSpec == Init /\\ [][Next]_vars\nP == " + strings.Repeat("TRUE /\\ ", 300) + "TRUE")
	if r := model(t, source, "SPECIFICATION Spec\nINVARIANT P"); r.Status != "not_checked" {
		t.Fatalf("syntax depth bound missing: %+v", r)
	}
}

func TestCommentsAndModuleDelimiters(t *testing.T) {
	source := scalar(`(*
====
(* ---- MODULE Fake ---- *)
*)
Init == x = "a\"b"
Next == UNCHANGED x
Spec == Init /\ [][Next]_vars
P == x = "a\"b"`)
	if r := model(t, source, "SPECIFICATION Spec\nINVARIANT P"); r.Status != "ok" {
		t.Fatalf("comments changed syntax: %+v", r)
	}
}

func TestProgressAcrossManyComponents(t *testing.T) {
	const steps = 8000
	source := scalar(fmt.Sprintf(`Init == x = 0
Next == x < %d /\ x' = x + 1
Spec == Init /\ [][Next]_vars /\ WF_vars(Next)
P == <> (x = %d)`, steps, steps))
	r := model(t, source, "SPECIFICATION Spec\nPROPERTY P")
	if r.Status != "ok" || !r.Complete || r.States != steps+1 || r.Transitions != 2*steps+1 {
		t.Fatalf("finite chain did not close: %+v", r)
	}
}

// This oracle enumerates short closed walks directly. It has no SCC algorithm
// and independently evaluates fairness from the original integer edge masks.
func badFairWalk(edges [3][3]bool, labels [2][3][3]bool) bool {
	reachable := [2]bool{true, edges[0][1]}
	for start := range 2 {
		if !reachable[start] {
			continue
		}
		var visit func([]int) bool
		visit = func(path []int) bool {
			last := path[len(path)-1]
			if len(path) > 1 && last == start {
				fair := true
				for action := range 2 {
					witnessed := false
					for i := 0; i+1 < len(path); i++ {
						from, to := path[i], path[i+1]
						enabled := false
						for dst := range 3 {
							enabled = enabled || (dst != from && labels[action][from][dst])
						}
						witnessed = witnessed || !enabled || (from != to && labels[action][from][to])
					}
					fair = fair && witnessed
				}
				if fair {
					return true
				}
			}
			if len(path) == 7 {
				return false
			}
			for to := range 2 {
				if to == last || edges[last][to] {
					if visit(append(path, to)) {
						return true
					}
				}
			}
			return false
		}
		if visit([]int{start}) {
			return true
		}
	}
	return false
}

func TestWeakFairnessAgainstWalkOracle(t *testing.T) {
	// Each possible labeling of the first edge gives an independent
	// group of 125 graphs. Keep at most five checker processes active.
	for first := range 5 {
		t.Run(fmt.Sprintf("first%d", first), func(t *testing.T) {
			t.Parallel()
			for code := first; code < 625; code += 5 {
				checkFairGraph(t, code)
			}
		})
	}
}

func checkFairGraph(t *testing.T, code int) {
	t.Helper()
	pairs := [][2]int{{0, 1}, {1, 0}, {0, 2}, {1, 2}}
	remaining := code
	var edges [3][3]bool
	var labels [2][3][3]bool
	clauses := make([][]string, 3)
	for _, pair := range pairs {
		digit := remaining % 5
		remaining /= 5
		if digit == 0 {
			continue
		}
		from, to := pair[0], pair[1]
		edges[from][to] = true
		term := fmt.Sprintf("(x = %d /\\ x' = %d)", from, to)
		clauses[0] = append(clauses[0], term)
		for action := range 2 {
			if digit == 4 || digit == action+2 {
				labels[action][from][to] = true
				clauses[action+1] = append(clauses[action+1], term)
			}
		}
	}
	definitions := make([]string, 3)
	for i, c := range clauses {
		definitions[i] = "FALSE"
		if len(c) > 0 {
			definitions[i] = strings.Join(c, " \\/ ")
		}
	}
	body := fmt.Sprintf("Init == x = 0\nNext == %s\nA == %s\nB == %s\nSpec == Init /\\ [][Next]_vars /\\ WF_vars(A) /\\ WF_vars(B)\nP == <> (x = 2)", definitions[0], definitions[1], definitions[2])
	r := model(t, scalar(body), "SPECIFICATION Spec\nPROPERTY P")
	want := "ok"
	if badFairWalk(edges, labels) {
		want = "violation"
	}
	if r.Status != want {
		t.Fatalf("graph %d: got %+v, want %s\n%s", code, r, want, body)
	}
	if r.Counterexample != nil {
		verifyWalk(t, r, edges, labels)
	}
}

func verifyWalk(t *testing.T, r report, edges [3][3]bool, labels [2][3][3]bool) {
	t.Helper()
	decode := func(path []map[string]any) []int {
		var out []int
		for _, s := range path {
			v, ok := s["x"].(json.Number)
			if !ok {
				t.Fatal("non-numeric trace state")
			}
			n, err := v.Int64()
			if err != nil || n < 0 || n > 1 {
				t.Fatalf("goal or invalid state in lasso: %v", v)
			}
			out = append(out, int(n))
		}
		return out
	}
	stem, cycle := decode(r.Counterexample.Stem), decode(r.Counterexample.Cycle)
	if len(stem) == 0 || stem[0] != 0 || len(cycle) < 2 || stem[len(stem)-1] != cycle[0] || cycle[0] != cycle[len(cycle)-1] {
		t.Fatal("invalid lasso endpoints")
	}
	for _, path := range [][]int{stem, cycle} {
		for i := 0; i+1 < len(path); i++ {
			if path[i] != path[i+1] && !edges[path[i]][path[i+1]] {
				t.Fatal("invalid lasso edge")
			}
		}
	}
	for action := range 2 {
		fair := false
		for i := 0; i+1 < len(cycle); i++ {
			from, to := cycle[i], cycle[i+1]
			enabled := false
			for dst := range 3 {
				enabled = enabled || (dst != from && labels[action][from][dst])
			}
			fair = fair || !enabled || (from != to && labels[action][from][to])
		}
		if !fair {
			t.Fatal("lasso is not weakly fair")
		}
	}
}

func BenchmarkLifetime(b *testing.B) {
	for b.Loop() {
		r := invoke(b, "-config", "../../spec/Progress.cfg", "../../spec/Lifetime.tla")
		if r.Status != "ok" {
			b.Fatal(r)
		}
	}
}
