// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package main_test

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type transition struct {
	Output string `json:"output"`
	Next   []int  `json:"next"`
}

type table struct {
	Events         []string     `json:"events"`
	States         []transition `json:"states"`
	Base           []int        `json:"base,omitempty"`
	Implementation []transition `json:"implementation,omitempty"`
	Visible        []string     `json:"visible,omitempty"`
	Labels         int          `json:"labels,omitempty"`
}

type analysisReport struct {
	Classes    []int
	Quotient   []transition
	Width      int
	Separation *struct {
		Left, Right, Suffix []int
		Outputs             [2]string
	}
	Mismatch *struct {
		Kind           string
		History, Other []int
	}
	Local   *table
	Encoder *struct {
		Size         int
		Emit, Decode [][3]int
		Update       [][4]int
	}
}

func residual(t testing.TB, source string, args ...string) report {
	t.Helper()
	file := filepath.Join(t.TempDir(), "machine.json")
	if err := os.WriteFile(file, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	return invoke(t, append(append([]string{"-residual"}, args...), file)...)
}

func (m table) check(t testing.TB, status string, args ...string) *analysisReport {
	t.Helper()
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	r := residual(t, string(data), args...)
	if r.Status != status || r.Complete != (status != "not_checked") || (r.Residual == nil) != (status == "not_checked") {
		t.Fatalf("want %s, got %+v for %s", status, r, data)
	}
	return r.Residual
}

func (m table) run(s int, path []int) int {
	for _, e := range path {
		s = m.States[s].Next[e]
	}
	return s
}

// Independent reference: breadth-first search the synchronous square
// without reading any equivalence classes. -1 denotes indistinguishability.
func (m table) distance(x, y int) int {
	queue := [][3]int{{x, y, 0}}
	seen := map[[2]int]bool{{x, y}: true}
	for i := 0; i < len(queue); i++ {
		p := queue[i]
		a, b := m.States[p[0]], m.States[p[1]]
		if a.Output != b.Output {
			return p[2]
		}
		for e, u := range a.Next {
			v := b.Next[e]
			if pair := [2]int{u, v}; !seen[pair] {
				seen[pair] = true
				queue = append(queue, [3]int{u, v, p[2] + 1})
			}
		}
	}
	return -1
}

func (m table) replay(t *testing.T, a *analysisReport) {
	t.Helper()
	w := a.Separation
	if w == nil || w.Left == nil || w.Right == nil || w.Suffix == nil {
		t.Fatalf("missing witness: %+v", a)
	}
	l, r := m.run(0, w.Left), m.run(0, w.Right)
	if m.Base != nil && m.Base[l] != m.Base[r] {
		t.Fatal("prefixes already distinguished by base")
	}
	if m.Visible != nil {
		project := func(path []int) []string {
			var out []string
			for _, e := range path {
				if name := m.Visible[e]; name != "" {
					out = append(out, name)
				}
			}
			return out
		}
		if !slices.Equal(project(w.Left), project(w.Right)) {
			t.Fatal("different local histories")
		}
	}
	want := [2]string{m.States[m.run(l, w.Suffix)].Output, m.States[m.run(r, w.Suffix)].Output}
	if want[0] == want[1] || want != w.Outputs || len(w.Suffix) != m.distance(l, r) {
		t.Fatalf("bad distinction %+v", w)
	}
}

func TestResidualQuotient(t *testing.T) {
	// A cycle through the first n states makes every one reachable.
	rng := rand.New(rand.NewPCG(7, 11))
	for n := 1; n <= 16; n++ {
		m := table{Events: []string{"advance", "choose", "hold"}}
		for i := range n {
			m.States = append(m.States, transition{fmt.Sprint(rng.IntN(3)), []int{(i + 1) % n, rng.IntN(n), i}})
		}
		m.States = append(m.States, transition{"unused", []int{n, n, n}})
		a := m.check(t, "ok")
		if a.Classes[n] != -1 || a.Classes[0] != 0 {
			t.Fatal(a.Classes)
		}
		classes := map[int]bool{}
		for i := range n {
			c := a.Classes[i]
			classes[c] = true
			q := a.Quotient[c]
			if q.Output != m.States[i].Output {
				t.Fatal("output")
			}
			for e, j := range m.States[i].Next {
				if q.Next[e] != a.Classes[j] {
					t.Fatal("transition")
				}
			}
			for j := range n {
				if (c == a.Classes[j]) != (m.distance(i, j) < 0) {
					t.Fatalf("incorrect classes %v", a.Classes)
				}
			}
		}
		if len(classes) != len(a.Quotient) {
			t.Fatal("unused quotient class")
		}
	}
	a := table{Events: []string{}, States: []transition{{"ok", []int{}}}}.check(t, "ok")
	if len(a.Quotient) != 1 || a.Quotient[0].Next == nil {
		t.Fatal("empty alphabet")
	}
}

func TestSeparationDepth(t *testing.T) {
	for n := 2; n <= 10; n++ {
		m := table{Events: []string{"idle", "tick"}, Base: make([]int, n)}
		for i := range n {
			m.States = append(m.States, transition{fmt.Sprint(i == n-1), []int{i, min(n-1, i+1)}})
		}
		a := m.check(t, "violation")
		m.replay(t, a)
		if len(a.Separation.Suffix) != n-2 || a.Width != n {
			t.Fatal(a)
		}
	}
}

func TestMapping(t *testing.T) {
	m := table{Events: []string{"settle", "return"}, States: []transition{
		{"held", []int{1, 0}}, {"held", []int{1, 2}}, {"returned", []int{2, 2}},
	}, Base: []int{0, 0, 1}}
	a := m.check(t, "violation")
	m.replay(t, a)
	if !slices.Equal(a.Separation.Suffix, []int{1}) || a.Mismatch.Kind != "step" ||
		!slices.Equal(a.Mismatch.History, []int{0, 1}) || !slices.Equal(a.Mismatch.Other, []int{1}) {
		t.Fatal(a)
	}
	m.Base = []int{0, 1, 2}
	m.Implementation = slices.Clone(m.States)
	m.check(t, "ok")
	m.Implementation[1].Output = "returned"
	if a := m.check(t, "violation"); a.Mismatch.Kind != "output" || !slices.Equal(a.Mismatch.History, []int{0}) {
		t.Fatal(a)
	}
	m.Implementation[1] = transition{"held", []int{1, 0}}
	if a := m.check(t, "violation"); a.Mismatch.Kind != "step" || !slices.Equal(a.Mismatch.History, []int{0, 1}) {
		t.Fatal(a)
	}
	// A proposed projection may preserve all outputs but fail to commute.
	m.Implementation = nil
	m.Base = []int{0, 0, 1}
	m.States[2].Output = "held"
	if a := m.check(t, "violation"); a.Width != 1 || a.Separation != nil || a.Mismatch == nil {
		t.Fatal(a)
	}
}

func TestLocalView(t *testing.T) {
	m := table{Events: []string{"stale", "match", "retry", "read"}, States: []transition{
		{"open", []int{0, 1, 1, 0}}, {"open", []int{1, 1, 1, 2}}, {"done", []int{2, 2, 2, 2}},
	}, Visible: []string{"", "ready", "ready", "read"}}
	local := m.check(t, "ok").Local
	if !slices.Equal(local.Events, []string{"ready", "read"}) || local.run(0, []int{0, 0, 1}) != 2 {
		t.Fatal(local)
	}
	local.check(t, "ok")
	m.Visible[1] = ""
	m.replay(t, m.check(t, "violation"))
	m.Visible = []string{"notice", "notice", "notice", "read"}
	m.replay(t, m.check(t, "violation"))
	m.Visible = []string{"", "", "", ""}
	m.States[2].Output = "open"
	if a := m.check(t, "ok"); len(a.Local.Events) != 0 || len(a.Local.States) != 1 {
		t.Fatal(a)
	}
}

// Reconstruct just the three reported functions and replay their product.
func (m table) checkEncoder(t *testing.T, a *analysisReport, width, size int) {
	t.Helper()
	enc := a.Encoder
	if a.Width != width || enc == nil || enc.Size != size {
		t.Fatalf("width %d, encoder %+v", a.Width, enc)
	}
	emit, decode := map[[2]int]int{}, map[[2]int]int{}
	move := map[[3]int]int{}
	for _, r := range enc.Emit {
		if r[2] < 0 || r[2] >= size {
			t.Fatal(r)
		}
		emit[[2]int{r[0], r[1]}] = r[2]
	}
	for _, r := range enc.Update {
		if r[3] < 0 || r[3] >= m.Labels {
			t.Fatal(r)
		}
		move[[3]int{r[0], r[1], r[2]}] = r[3]
	}
	for _, r := range enc.Decode {
		decode[[2]int{r[0], r[1]}] = r[2]
	}
	queue := [][2]int{{0, 0}}
	seen := map[[2]int]bool{{0, 0}: true}
	for i := 0; i < len(queue); i++ {
		s, l := queue[i][0], queue[i][1]
		b := m.Base[s]
		if c, ok := decode[[2]int{b, l}]; !ok || c != a.Classes[s] {
			t.Fatalf("bad decoder for %v", queue[i])
		}
		for e, v := range m.States[s].Next {
			h, ok := emit[[2]int{b, e}]
			nl, found := move[[3]int{l, e, h}]
			if !ok || !found {
				t.Fatal("missing transition")
			}
			next := [2]int{v, nl}
			if !seen[next] {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
}

func TestSignalMinimum(t *testing.T) {
	// Enumerate every two-label update on one letter independently.
	// The base alternates, the extra observation is a bit on a four-cycle.
	for bits := range 16 {
		m := table{Events: []string{"tick"}, Base: []int{0, 1, 0, 1}, Labels: 2}
		for i := range 4 {
			m.States = append(m.States, transition{fmt.Sprint(bits >> i & 1), []int{(i + 1) % 4}})
		}
		width := 1
		if bits&3 != bits>>2 {
			width = 2
		}
		want := 2
		for update := range 4 {
			valid := true
			decoder := map[[2]int]string{}
			label := 0
			for i := range 9 { // eight joint states, then a repeat
				key := [2]int{i % 2, label}
				o := m.States[i%4].Output
				if before, ok := decoder[key]; ok && o != before {
					valid = false
				}
				decoder[key] = o
				label = update >> label & 1
			}
			if valid {
				want = 1
			}
		}
		a := m.check(t, "ok")
		m.checkEncoder(t, a, width, want)
	}
}

// At tick two the pending window closes. Completion is then irrelevant.
// Both completion-bit values can represent the single closed state.
func TestOverlappingLabels(t *testing.T) {
	m := table{Events: []string{"tick", "complete"}, Base: []int{0, 1, 2, 0, 1}, Labels: 2, States: []transition{
		{"pending", []int{1, 3}}, {"pending", []int{2, 4}}, {"closed", []int{2, 2}},
		{"done", []int{4, 3}}, {"done", []int{2, 4}},
	}}
	a := m.check(t, "ok")
	m.checkEncoder(t, a, 2, 1)
	var seen [2]bool
	for _, entry := range a.Encoder.Decode {
		if entry[0] == 2 && entry[2] == a.Classes[2] {
			seen[entry[1]] = true
		}
	}
	if !seen[0] || !seen[1] {
		t.Fatalf("missing overlap at the closed state: %v", a.Encoder.Decode)
	}
}

// A known one-signal solution needs just one pass over the reachable pairs.
func TestRawObserver(t *testing.T) {
	m := table{Events: []string{"next"}, Labels: 2, States: []transition{
		{"open", []int{1}}, {"closed", []int{0}},
	}}
	m.Base = []int{0, 1}
	m.checkEncoder(t, m.check(t, "ok", "-max-steps", "2"), 1, 1)
	m.Base = []int{0, 0}
	m.checkEncoder(t, m.check(t, "ok", "-max-steps", "2"), 2, 1)
}

func TestDeadlineSignals(t *testing.T) {
	data, err := os.ReadFile("testdata/deadline.json")
	if err != nil {
		t.Fatal(err)
	}
	var m table
	if err := json.Unmarshal(data, &m); err != nil || m.Labels != 4 {
		t.Fatalf("deadline input: %v, labels %d", err, m.Labels)
	}
	m.checkEncoder(t, m.check(t, "ok"), 4, 2)
	m.Labels = 3
	a := m.check(t, "violation")
	m.replay(t, a)
	if a.Width != 4 || a.Encoder != nil {
		t.Fatal(a)
	}
	m.Labels = 5
	m.checkEncoder(t, m.check(t, "ok"), 4, 1)
	m.check(t, "not_checked", "-max-steps", "36")
	m.check(t, "not_checked", "-max-states", "6")
}

func TestTableAdmission(t *testing.T) {
	const valid = `{"events":["e"],"states":[{"output":"x","next":[0]}]}`
	for _, bad := range []string{
		`{`, `{}`, `null`, `{"events":[]}`, `{"events":["x","x"]}`,
		`{"events":[],"events":[]}`, `{"events":[],"typo":0}`,
		`{"events":["e"],"states":[{"output":"x"}]}`,
		`{"events":["e"],"states":[{"output":"x","next":[null]}]}`,
		`{"events":["e"],"states":[{"output":"x","next":[1]}]}`,
		valid[:len(valid)-1] + `,"visible":[]}`,
		valid[:len(valid)-1] + `,"base":[1]}`,
		valid[:len(valid)-1] + `,"labels":1}`,
		valid[:len(valid)-1] + `,"base":[0],"implementation":[]}`,
	} {
		if r := residual(t, bad); r.Status != "not_checked" || r.Complete || r.Error == "" {
			t.Fatal(r)
		}
	}
	for _, args := range [][]string{{"-proof", "unused"}, {"-config", "unused"}, {"-max-steps", "0"}} {
		if r := residual(t, valid, args...); r.Status != "not_checked" {
			t.Fatal(r)
		}
	}
	if r := invoke(t, "-residual"); r.Status != "not_checked" {
		t.Fatal(r)
	}
	m := table{Events: []string{"e", "f"}, States: []transition{{"x", []int{1, 1}}, {"x", []int{1, 0}}}}
	for _, name := range []string{"-max-states", "-max-transitions", "-max-values", "-max-steps"} {
		m.check(t, "not_checked", name, "1")
	}
}
