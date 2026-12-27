// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package main

import "fmt"

// The proposed base is usable on its own only if it determines a target
// class AND its next value depends solely on its current value and event.
func (g *exploration) inspectBase(a *analysis) {
	first := map[int]int{}
	fibers := map[int]map[int]bool{}
	for _, s := range g.order {
		b, c := g.Base[s], a.Classes[s]
		if fibers[b] == nil {
			first[b] = s
			fibers[b] = map[int]bool{}
		}
		fibers[b][c] = true
		a.Width = max(a.Width, len(fibers[b]))
		rep := first[b]
		if a.Separation == nil && c != a.Classes[rep] {
			a.Separation = g.separate(g.history(rep), g.history(s))
		}
		if a.Mismatch != nil {
			continue
		}
		if g.Implementation != nil && g.Implementation[b].Output != g.States[s].Output {
			a.Mismatch = &mismatch{Kind: "output", History: g.history(s), Expected: g.States[s].Output, Actual: g.Implementation[b].Output}
			continue
		}
		for e, t := range g.States[s].Next {
			actual := g.Base[g.States[rep].Next[e]]
			if g.Implementation != nil {
				actual = g.Implementation[b].Next[e]
			}
			if want := g.Base[t]; actual != want {
				a.Mismatch = &mismatch{Kind: "step", History: append(g.history(s), e), Expected: want, Actual: actual}
				if g.Implementation == nil {
					a.Mismatch.Other = append(g.history(rep), e)
				}
				break
			}
		}
	}
}

// Every hidden letter must stutter on the quotient. All letters bearing
// one visible name must induce the same transition there.
func (g *exploration) project(a *analysis) {
	first := map[string]int{}
	var keep []int
	local := machine{Events: []string{}, States: make([]row, len(a.Quotient))}
	for e, name := range g.Visible {
		if name == "" {
			continue
		}
		if _, ok := first[name]; !ok {
			first[name] = e
			keep = append(keep, e)
			local.Events = append(local.Events, name)
		}
	}
	for _, s := range g.order {
		for e, name := range g.Visible {
			t := s
			if name != "" {
				t = g.States[s].Next[first[name]]
			}
			if a.Classes[t] != a.Classes[g.States[s].Next[e]] {
				right := g.history(s)
				if name != "" {
					right = append(right, first[name])
				}
				a.Separation = g.separate(append(g.history(s), e), right)
				return
			}
		}
	}
	for i, r := range a.Quotient {
		next := make([]int, len(keep))
		for j, e := range keep {
			next[j] = r.Next[e]
		}
		local.States[i] = row{r.Output, next}
	}
	a.Local = &local
}

func analyze(source string, b bounds) (result, error) {
	m, err := readMachine(source, b)
	if err != nil {
		return result{}, err
	}
	g := m.explore()
	a, err := g.minimize(&b.steps)
	if err != nil {
		return result{}, err
	}
	r := result{Status: "ok", States: len(g.order), Transitions: len(g.order) * len(m.Events), Complete: true, Residual: a}
	if m.Visible != nil {
		g.project(a)
	}
	if m.Base != nil {
		g.inspectBase(a)
	}
	if a.Separation != nil && a.Separation.Outputs[0] == a.Separation.Outputs[1] {
		return result{}, fmt.Errorf("distinguishing suffix did not replay")
	}
	if a.Mismatch != nil || a.Separation != nil && (m.Labels == 0 || m.Labels < a.Width) {
		r.Status = "violation"
	} else if m.Labels > 0 {
		a.Encoder, err = g.synthesize(a, b)
		if err != nil {
			return result{}, err
		}
	}
	return r, nil
}
