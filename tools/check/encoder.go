// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package main

import "fmt"

// Sparse tables. Start at label zero. The decoder returns a quotient
// index so its output can answer every requested question.
type encoder struct {
	Size   int      `json:"size"`
	Emit   [][3]int `json:"emit"`   // base, event, signal
	Update [][4]int `json:"update"` // label, event, signal, next label
	Decode [][3]int `json:"decode"` // base, label, class
}

// A choice is one cell of an unknown deterministic program. A negative
// signal denotes the producer table, which sees the base but not the label.
type cell struct{ state, event, signal int }
type choice struct {
	cell
	value, limit int
}

type program map[cell]int

// Execute from scratch until a collision, a missing instruction or closure.
// Equal (base,label) pairs must decode alike. A logical state can still
// appear with several labels, so searching only partitions would lose solutions.
func (g *exploration) execute(a *analysis, p program, size int, b *bounds) (*encoder, *choice, error) {
	type pair struct{ state, label int }
	queue := []pair{{0, 0}}
	answers := map[[2]int]int{{0, 0}: a.Classes[0]}
	labels := 1
	tags := map[int]int{}
	decode := [][3]int{{0, 0, a.Classes[0]}}
	for head := 0; head < len(queue); head++ {
		x := queue[head]
		base := g.Base[x.state]
		for e, t := range g.States[x.state].Next {
			if b.steps == 0 {
				return nil, nil, fmt.Errorf("encoder step limit exceeded")
			}
			b.steps--
			emit := cell{base, e, -1}
			tag, ok := p[emit]
			if !ok {
				return nil, &choice{emit, 0, min(size, tags[e]+1)}, nil
			}
			tags[e] = max(tags[e], tag+1)
			update := cell{x.label, e, tag}
			label, ok := p[update]
			if !ok {
				return nil, &choice{update, 0, min(g.Labels, labels+1)}, nil
			}
			labels = max(labels, label+1)
			key := [2]int{g.Base[t], label}
			if c, found := answers[key]; found {
				if c != a.Classes[t] {
					return nil, nil, nil
				}
				// The base and class both step deterministically. With
				// the same label their future instructions also agree.
				continue
			}
			if len(queue) >= b.states {
				return nil, nil, fmt.Errorf("encoder state limit exceeded")
			}
			answers[key] = a.Classes[t]
			decode = append(decode, [3]int{g.Base[t], label, a.Classes[t]})
			queue = append(queue, pair{t, label})
		}
	}
	return &encoder{Size: size, Emit: [][3]int{}, Update: [][4]int{}, Decode: decode}, nil, nil
}

// During discovery, names can be assigned in order of first use. Signal
// names are local to each letter. Label names are shared across all letters.
func (g *exploration) synthesize(a *analysis, b bounds) (*encoder, error) {
	bases := map[int]bool{}
	for _, s := range g.order {
		bases[g.Base[s]] = true
	}
	for size := 1; size <= len(bases); size++ {
		p := program{}
		var stack []choice
		if size == 1 {
			// The signal is fixed. Use a constant label when the base
			// suffices, or track the quotient directly when it fits.
			fix := func(k cell, value int) {
				if _, ok := p[k]; !ok {
					p[k] = value
					stack = append(stack, choice{k, value, value + 1})
				}
			}
			for _, s := range g.order {
				for e, t := range g.States[s].Next {
					fix(cell{g.Base[s], e, -1}, 0)
					if a.Width == 1 {
						fix(cell{0, e, 0}, 0)
					} else if len(a.Quotient) <= g.Labels {
						fix(cell{a.Classes[s], e, 0}, a.Classes[t])
					}
				}
			}
		}
		for {
			enc, missing, err := g.execute(a, p, size, &b)
			if err != nil {
				return nil, err
			}
			if enc != nil {
				for _, c := range stack {
					if c.signal < 0 {
						enc.Emit = append(enc.Emit, [3]int{c.state, c.event, c.value})
					} else {
						enc.Update = append(enc.Update, [4]int{c.state, c.event, c.signal, c.value})
					}
				}
				return enc, nil
			}
			if missing != nil {
				stack = append(stack, *missing)
				p[missing.cell] = 0
				continue
			}
			// The conflict persists in every extension of this assignment.
			for len(stack) > 0 {
				last := &stack[len(stack)-1]
				last.value++
				if last.value < last.limit {
					p[last.cell] = last.value
					break
				}
				delete(p, last.cell)
				stack = stack[:len(stack)-1]
			}
			if len(stack) == 0 {
				break
			}
		}
	}
	// Sending the entire base always suffices when Labels >= Width.
	return nil, fmt.Errorf("no encoding even with full base information")
}
