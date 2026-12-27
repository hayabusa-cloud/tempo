// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

//go:build tempo_verify

package tempo_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"code.hybscloud.com/tempo"
)

type observationRow struct {
	Output string `json:"output"`
	Next   []int  `json:"next"`
}

type observationTable struct {
	Events         []string         `json:"events"`
	States         []observationRow `json:"states"`
	Base           []int            `json:"base,omitempty"`
	Implementation []observationRow `json:"implementation,omitempty"`
	Visible        []string         `json:"visible,omitempty"`
}

type observationResult struct {
	Quotient   []observationRow
	Width      int
	Separation *struct{ Left, Right, Suffix []int }
}

func (m observationTable) check(t *testing.T, c checker, exit int) observationResult {
	t.Helper()
	file := filepath.Join(t.TempDir(), "machine.json")
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	data = c.run(t, exit, "-residual", file)
	var r struct {
		Complete            bool
		States, Transitions int
		Residual            observationResult
	}
	if err := json.Unmarshal(data, &r); err != nil || !r.Complete || r.States != len(m.States) || r.Transitions != len(m.States)*len(m.Events) {
		t.Fatalf("incomplete observation check: %v\n%s", err, data)
	}
	return r.Residual
}

// Tabulate Step itself. Only the observation and proposed representation
// vary across the checks below.
func reachable[S comparable, E any](initial S, events []E, step func(S, E) S) ([]S, []observationRow) {
	states := []S{initial}
	ids := map[S]int{initial: 0}
	var rows []observationRow
	for i := 0; i < len(states); i++ {
		var row observationRow
		for _, e := range events {
			next := step(states[i], e)
			id, ok := ids[next]
			if !ok {
				id = len(states)
				ids[next] = id
				states = append(states, next)
			}
			row.Next = append(row.Next, id)
		}
		rows = append(rows, row)
	}
	return states, rows
}

func TestFiniteObservations(t *testing.T) {
	c := buildChecker(t)
	t.Run("lifetime", c.lifetime)
	t.Run("joint", c.joint)
	t.Run("generations", c.generations)
}

// The deadline fixture keeps just the request's completion and expiry.
// Its two letters also form a subalphabet of the full product, so a
// lower bound here applies even when the loan never changes.
func TestDeadlineFixture(t *testing.T) {
	data, err := os.ReadFile("tools/check/testdata/deadline.json")
	if err != nil {
		t.Fatal(err)
	}
	var m observationTable
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Events, []string{"tick", "complete"}) || len(m.States) != 6 ||
		!slices.Equal(m.Base, []int{0, 0, 0, 0, 1, 1}) {
		t.Fatal(m)
	}
	index := func(r request) int {
		if !r.Complete {
			return r.Now
		}
		if r.Expired {
			return 5
		}
		return 4
	}
	events := []event{tick, complete}
	states, _ := reachable(request{Origin: origin, Deadline: deadline}, events, request.Step)
	want := map[[2]bool]string{
		{}: "open", {false, true}: "expired", {true, false}: "done", {true, true}: "late",
	}
	for _, r := range states {
		i := index(r)
		row := m.States[i]
		if row.Output != want[[2]bool{r.Complete, r.Expired}] || len(row.Next) != len(events) {
			t.Fatalf("state %d: %v, got %v", i, r, row)
		}
		for j, e := range events {
			if row.Next[j] != index(r.Step(e)) {
				t.Fatalf("state %d, event %s: %v", i, m.Events[j], row)
			}
		}
	}
}

func (c checker) lifetime(t *testing.T) {
	type state = tempo.Product[request, loan, event, request, loan]
	initial := tempo.Both(request{Origin: origin, Deadline: deadline}, loan{})
	var m observationTable
	var events []event
	for _, e := range lifetimeEvents {
		events = append(events, e.value)
		m.Events = append(m.Events, e.name)
	}
	states, rows := reachable(initial, events, state.Step)
	if len(states) != 324 {
		t.Fatal(len(states))
	}
	m.States = rows
	// Try keeping just the two displayed answers.
	for i, s := range states {
		o := s.Observe()
		var bits summary
		if o.Left.Complete {
			bits |= completed
		}
		if o.Right.Returned {
			bits |= returned
		}
		m.Base = append(m.Base, int(bits))
		rows[i].Output = fmt.Sprint(bits.Observe())
	}
	a := m.check(t, c, 1)
	w := a.Separation
	if len(a.Quotient) != 6 || w == nil || !slices.Equal(w.Suffix, []int{slices.Index(events, returnLoan)}) {
		t.Fatalf("missing distinguishing return: %+v", a)
	}
	replay := func(path []int) state {
		s := initial
		for _, e := range path {
			s = s.Step(events[e])
		}
		return s
	}
	left, right := replay(w.Left), replay(w.Right)
	x, y := left.Observe(), right.Observe()
	if x.Left.Complete != y.Left.Complete || x.Right.Returned != y.Right.Returned ||
		left.Step(returnLoan).Observe().Right.Returned == right.Step(returnLoan).Observe().Right.Returned {
		t.Fatal("witness failed on Go states")
	}

	// Check the actual compact code, including attempts to return too early.
	for i, s := range states {
		o := s.Observe().Right
		if o.Settled && !o.Returned {
			m.Base[i] |= int(settled)
		}
	}
	for s := summary(0); s < 6; s++ {
		r := observationRow{Output: fmt.Sprint(s.Observe())}
		for _, e := range events {
			r.Next = append(r.Next, int(s.Step(e)))
		}
		m.Implementation = append(m.Implementation, r)
	}
	if a := m.check(t, c, 0); len(a.Quotient) != 6 || a.Width != 1 {
		t.Fatal(a)
	}

	// Price two observation changes against the same six-state base.
	m.Implementation = nil
	for i, s := range states {
		rows[i].Output = fmt.Sprint(summary(m.Base[i]).Observe(), s.Observe().Right.Settled)
	}
	if a := m.check(t, c, 0); len(a.Quotient) != 6 || a.Width != 1 {
		t.Fatal(a)
	}
	for i, s := range states {
		rows[i].Output = fmt.Sprint(summary(m.Base[i]).Observe(), s.Observe().Left.Expired)
	}
	if a := m.check(t, c, 1); len(a.Quotient) != 18 || a.Width != 4 {
		t.Fatal(a)
	}
}

type latch struct {
	on   event
	seen bool
}

func (l latch) Step(e event) latch { l.seen = l.seen || e == l.on; return l }
func (l latch) Observe() bool      { return l.seen }

func (c checker) joint(t *testing.T) {
	type pair = tempo.Product[latch, latch, event, bool, bool]
	for _, tc := range []struct {
		right event
		want  int
	}{{complete, 2}, {settle, 4}} {
		initial := tempo.Both(latch{on: complete}, latch{on: tc.right})
		states, rows := reachable(initial, []event{complete, settle}, pair.Step)
		for i, s := range states {
			rows[i].Output = fmt.Sprint(s.Observe())
		}
		m := observationTable{Events: []string{"complete", "settle"}, States: rows}
		if a := m.check(t, c, 0); len(a.Quotient) != tc.want {
			t.Fatal(a)
		}
	}
}

func (c checker) generations(t *testing.T) {
	old, current := notice{0, settle}, notice{1, settle}
	reuse := notice{1, admit}
	silence := notice{1, tick}
	events := []notice{old, current, reuse, silence, old}
	initial := receipt{}
	states, rows := reachable(initial, events, receipt.Step)
	for i, s := range states {
		rows[i].Output = fmt.Sprint(s.Observe())
	}
	m := observationTable{
		Events: []string{"settle0", "settle1", "reuse", "tick", "duplicate0"}, States: rows,
		Visible: []string{"settle0", "settle1", "reuse", "", "settle0"},
	}
	if a := m.check(t, c, 0); len(a.Quotient) != 4 {
		t.Fatal(a)
	}
	// A missing notification and a missing generation are different losses.
	for _, view := range [][]string{
		{"settle0", "", "reuse", "", "settle0"},
		{"settle", "settle", "reuse", "", "settle"},
	} {
		m.Visible = view
		w := m.check(t, c, 1).Separation
		if w == nil {
			t.Fatal("missing collision")
		}
		replay := func(path []int) ([]string, bool) {
			var seen []string
			s := initial
			for _, e := range append(slices.Clone(path), w.Suffix...) {
				s = s.Step(events[e])
				if view[e] != "" {
					seen = append(seen, view[e])
				}
			}
			return seen, s.Observe()
		}
		x, a := replay(w.Left)
		y, b := replay(w.Right)
		if !slices.Equal(x, y) || a == b {
			t.Fatalf("invalid witness: %v %v, %v %v", x, a, y, b)
		}
	}
}
