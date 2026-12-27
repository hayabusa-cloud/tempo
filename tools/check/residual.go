// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Rows describe total Moore machines. State zero is initial in every table.
type row struct {
	Output string `json:"output"`
	Next   []int  `json:"next"`
}

type machine struct {
	Events         []string `json:"events"`
	States         []row    `json:"states"`
	Base           []int    `json:"base,omitempty"`
	Implementation []row    `json:"implementation,omitempty"`
	Visible        []string `json:"visible,omitempty"`
	Labels         int      `json:"labels,omitempty"`
}

type analysis struct {
	Classes    []int       `json:"classes"`
	Quotient   []row       `json:"quotient"`
	Width      int         `json:"width,omitempty"`
	Separation *separation `json:"separation,omitempty"`
	Mismatch   *mismatch   `json:"mismatch,omitempty"`
	Local      *machine    `json:"local,omitempty"`
	Encoder    *encoder    `json:"encoder,omitempty"`
}

// The prefixes start at state zero. Each is followed by the same suffix.
type separation struct {
	Left    []int     `json:"left"`
	Right   []int     `json:"right"`
	Suffix  []int     `json:"suffix"`
	Outputs [2]string `json:"outputs"`
}

type mismatch struct {
	Kind     string `json:"kind"`
	History  []int  `json:"history"`
	Other    []int  `json:"other,omitempty"`
	Expected any    `json:"expected"`
	Actual   any    `json:"actual"`
}

func (m machine) validate(b bounds) error {
	if m.Events == nil || len(m.Events) > b.values {
		return fmt.Errorf("missing events or alphabet exceeds limit")
	}
	seen := map[string]bool{}
	for _, name := range m.Events {
		if name == "" || seen[name] {
			return fmt.Errorf("invalid or repeated event %q", name)
		}
		seen[name] = true
	}
	for _, table := range [][]row{m.States, m.Implementation} {
		if len(table) > b.states || len(table) > 0 && len(m.Events) > b.transitions/len(table) {
			return fmt.Errorf("state or transition limit exceeded")
		}
		for i, r := range table {
			if r.Output == "" || r.Next == nil || len(r.Next) != len(m.Events) {
				return fmt.Errorf("state %d needs an output and one successor per event", i)
			}
			for _, v := range r.Next {
				if v < 0 || v >= len(table) {
					return fmt.Errorf("successor of state %d out of range", i)
				}
			}
		}
	}
	if len(m.States) == 0 {
		return fmt.Errorf("missing initial state")
	}
	if m.Visible != nil && (len(m.Visible) != len(m.Events) || m.Base != nil) {
		return fmt.Errorf("visible needs one name per event and no base")
	}
	if m.Labels < 0 || m.Labels > 0 && (m.Implementation != nil || m.Base == nil) {
		return fmt.Errorf("labels requires a base without an implementation and a nonnegative budget")
	}
	if m.Base != nil || m.Implementation != nil {
		if len(m.Base) != len(m.States) || m.Base[0] != 0 {
			return fmt.Errorf("base must map every state and start at zero")
		}
		n := len(m.States)
		if m.Implementation != nil {
			n = len(m.Implementation)
		}
		for _, v := range m.Base {
			if v < 0 || v >= n {
				return fmt.Errorf("base index %d out of range", v)
			}
		}
	}
	return nil
}

// In JSON null can silently become a zero successor or a hidden letter.
func readMachine(source string, b bounds) (machine, error) {
	var m machine
	dec := jsontext.NewDecoder(strings.NewReader(source))
	for {
		tok, err := dec.ReadToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return m, err
		}
		if tok.Kind() == 'n' {
			return m, fmt.Errorf("null is not a machine value")
		}
	}
	if err := json.Unmarshal([]byte(source), &m, json.RejectUnknownMembers(true)); err != nil {
		return m, err
	}
	return m, m.validate(b)
}

type exploration struct {
	machine
	order, parent, via []int
	layers             [][]int
}

func (m machine) explore() *exploration {
	g := &exploration{machine: m, order: []int{0}, parent: make([]int, len(m.States)), via: make([]int, len(m.States))}
	g.parent[0] = -1
	for i := 0; i < len(g.order); i++ {
		s := g.order[i]
		for e, t := range m.States[s].Next {
			if g.parent[t] != 0 {
				continue
			}
			// Store parent + 1 so zero means unvisited.
			g.parent[t], g.via[t] = s+1, e
			g.order = append(g.order, t)
		}
	}
	return g
}

func (g *exploration) history(s int) []int {
	path := []int{}
	for s != 0 {
		path = append(path, g.via[s])
		s = g.parent[s] - 1
	}
	slices.Reverse(path)
	return path
}

// First-occurrence numbering gives a reproducible table in BFS order.
func partition[K comparable](g *exploration, key func(int) K) ([]int, int) {
	ids := make(map[K]int)
	classes := make([]int, len(g.States))
	for i := range classes {
		classes[i] = -1
	}
	for _, s := range g.order {
		k := key(s)
		c, ok := ids[k]
		if !ok {
			c = len(ids)
			ids[k] = c
		}
		classes[s] = c
	}
	return classes, len(ids)
}

// Each round intersects the previous relation with one condition per
// letter. All successor classes must come from the SAME previous round.
func (g *exploration) minimize(steps *int) (*analysis, error) {
	cls, n := partition(g, func(s int) string { return g.States[s].Output })
	for {
		g.layers = append(g.layers, cls)
		if n == len(g.order) || len(g.Events) == 0 {
			break
		}
		prev, count := cls, n
		for e := range g.Events {
			if *steps < len(g.States) {
				return nil, fmt.Errorf("refinement step limit exceeded")
			}
			*steps -= len(g.States)
			cls, n = partition(g, func(s int) [2]int { return [2]int{cls[s], prev[g.States[s].Next[e]]} })
		}
		if n == count {
			break
		}
	}
	q := make([]row, n)
	for _, s := range g.order {
		if q[cls[s]].Output != "" {
			continue
		}
		r := g.States[s]
		next := make([]int, len(r.Next))
		for e, t := range r.Next {
			next[e] = cls[t]
		}
		q[cls[s]] = row{r.Output, next}
	}
	return &analysis{Classes: cls, Quotient: q}, nil
}

func (m machine) run(s int, word []int) int {
	for _, e := range word {
		s = m.States[s].Next[e]
	}
	return s
}

// Descend one depth per letter from the first separating partition.
// Replay against the source, including both access paths and the empty suffix.
func (g *exploration) separate(left, right []int) *separation {
	x, y := g.run(0, left), g.run(0, right)
	suffix := []int{}
	for d, cls := range g.layers {
		if cls[x] == cls[y] {
			continue
		}
		for ; d > 0; d-- {
			prev := g.layers[d-1]
			for e, u := range g.States[x].Next {
				v := g.States[y].Next[e]
				if prev[u] != prev[v] {
					suffix = append(suffix, e)
					x, y = u, v
					break
				}
			}
		}
		break
	}
	return &separation{left, right, suffix, [2]string{
		g.States[g.run(g.run(0, left), suffix)].Output,
		g.States[g.run(g.run(0, right), suffix)].Output,
	}}
}
