// ©Robin He and Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"slices"
)

type expression struct {
	node    *node
	context context
}
type assignment struct {
	name       string
	expression expression
	choose     bool
}
type guard struct {
	expression
	bind *value // A deferred argument binds its value instead of testing it.
}
type alternative struct {
	assignments []assignment
	guards      []guard
}

func predicateGuard(n *node, c context) []alternative {
	g := guard{expression: expression{n, c}}
	return []alternative{{guards: []guard{g}}}
}

func (e *evaluator) conjoin(left, right []alternative) ([]alternative, error) {
	if len(right) > 0 && len(left) > e.maxValues/len(right) {
		return nil, fmt.Errorf("action alternative bound exceeded")
	}
	var out []alternative
	for _, a := range left {
		for _, b := range right {
			if len(a.assignments)+len(b.assignments)+len(a.guards)+len(b.guards) > e.maxValues {
				return nil, fmt.Errorf("action clause bound exceeded")
			}
			out = append(out, alternative{
				assignments: slices.Concat(a.assignments, b.assignments),
				guards:      slices.Concat(a.guards, b.guards),
			})
		}
	}
	return out, nil
}

// Alternatives retain expressions until guards have been checked. Conjunction
// is a Cartesian product, not an imperative sequence of assignments.
func (e *evaluator) alternatives(n *node, c context, initial bool) ([]alternative, error) {
	if err := e.spend(); err != nil {
		return nil, err
	}
	// A choice that supplies assignments can read only what is already known.
	// A predicate can wait until the complete candidate is available.
	target, available := assignNext, 1
	if initial {
		target, available = assignInitial, 0
	}
	switch {
	case n.op == "group":
		return e.alternatives(n.args[0], c, initial)
	case n.op == "name" || n.op == "call":
		_, bound := c.locals[n.text]
		if _, ok := e.module.defs[n.text]; ok && !bound {
			call, err := e.call(n, c, initial)
			if err != nil {
				return nil, err
			}
			// Expansion can expose a closed guard that disables the branch.
			alts, err := e.alternatives(call.body, call.local, initial)
			if err != nil || len(call.pending) == 0 {
				return alts, err
			}
			// Bind outer arguments before any nested guard can read them.
			return e.conjoin([]alternative{{guards: call.pending}}, alts)
		}
	case n.op == "binary" && (n.text == "/\\" || n.text == "\\/"):
		left, err := e.alternatives(n.args[0], c, initial)
		if err != nil {
			return nil, err
		}
		right, err := e.alternatives(n.args[1], c, initial)
		if err != nil {
			return nil, err
		}
		if n.text == "\\/" {
			if len(left)+len(right) > e.maxValues {
				return nil, fmt.Errorf("action alternative bound exceeded")
			}
			return append(left, right...), nil
		}
		return e.conjoin(left, right)
	case n.op == "binary" && (n.text == "=" || n.text == "\\in"):
		if n.assigns&target != 0 {
			lhs := n.args[0].ungroup()
			level, err := e.module.expressionLevel(n.args[1], c)
			if err != nil {
				return nil, err
			}
			if level > available {
				return nil, fmt.Errorf("assignment to %s depends on an initial or primed variable", lhs.text)
			}
			return []alternative{{assignments: []assignment{{name: lhs.text, expression: expression{n.args[1], c}, choose: n.text == "\\in"}}}}, nil
		}
	case n.op == "UNCHANGED":
		if initial {
			return nil, fmt.Errorf("UNCHANGED is not an initial predicate")
		}
		names, err := e.module.variableList(n.args[0], 0)
		if err != nil {
			return nil, err
		}
		a := alternative{}
		for _, name := range names {
			if _, ok := c.locals[name]; ok {
				return nil, fmt.Errorf("UNCHANGED variable is shadowed")
			}
			a.assignments = append(a.assignments, assignment{name: name, expression: expression{&node{op: "name", text: name}, c}})
		}
		return []alternative{a}, nil
	case n.op == "\\E":
		level, err := e.module.expressionLevel(n.args[0], c)
		if err != nil {
			return nil, err
		}
		if initial && level > 0 {
			if n.assigns&target == 0 {
				return predicateGuard(n, c), nil
			}
			return nil, fmt.Errorf("initial quantifier domain depends on a state")
		}
		domain, err := e.eval(n.args[0], c)
		if err != nil {
			return nil, err
		}
		items, err := e.enumerate(domain)
		if err != nil {
			return nil, err
		}
		var out []alternative
		for _, v := range items {
			part, err := e.alternatives(n.args[1], c.bind(n.text, v), initial)
			if err != nil {
				return nil, err
			}
			if len(out)+len(part) > e.maxValues {
				return nil, fmt.Errorf("action alternative bound exceeded")
			}
			out = append(out, part...)
		}
		return out, nil
	case n.op == "if":
		level, err := e.module.expressionLevel(n.args[0], c)
		if err != nil {
			return nil, err
		}
		if level > available {
			if n.assigns&target == 0 {
				return predicateGuard(n, c), nil
			}
			return nil, fmt.Errorf("action IF guard depends on an unknown state")
		}
		v, err := e.eval(n.args[0], c)
		if err != nil {
			return nil, err
		}
		yes, err := v.truth()
		if err != nil {
			return nil, err
		}
		if yes {
			return e.alternatives(n.args[1], c, initial)
		}
		return e.alternatives(n.args[2], c, initial)
	}
	level, err := e.module.expressionLevel(n, c)
	if err != nil {
		return nil, err
	}
	if level > available+1 {
		return nil, fmt.Errorf("temporal expression in a state relation")
	}
	return predicateGuard(n, c), nil
}

func (e *evaluator) successors(n *node, before state, initial bool) ([]state, error) {
	alts, err := e.alternatives(n, context{before: before}, initial)
	if err != nil {
		return nil, err
	}
	unique := map[string]bool{}
	var out []state
	for _, a := range alts {
		var post []guard
		enabled := true
		for _, g := range a.guards {
			level, err := e.module.expressionLevel(g.node, g.context)
			if err != nil {
				return nil, err
			}
			limit := 1
			if initial {
				limit = 0
			}
			if level > limit {
				post = append(post, g)
				continue
			}
			v, err := e.eval(g.node, g.context)
			if err != nil {
				return nil, err
			}
			yes, err := v.truth()
			if err != nil {
				return nil, err
			}
			// A false guard skips assignments. Other available guards can still fail.
			enabled = enabled && yes
		}
		if !enabled {
			continue
		}
		choices := []state{{}}
		assigned := map[string]bool{}
		for _, as := range a.assignments {
			if assigned[as.name] {
				return nil, fmt.Errorf("multiple assignments to %s are outside the constructive fragment", as.name)
			}
			assigned[as.name] = true
			v, err := e.eval(as.expression.node, as.expression.context)
			if err != nil {
				return nil, err
			}
			items := []value{v}
			if as.choose {
				items, err = e.enumerate(v)
				if err != nil {
					return nil, err
				}
			}
			if len(items) > 0 && len(choices) > e.maxValues/len(items) {
				return nil, fmt.Errorf("successor enumeration bound exceeded")
			}
			var next []state
			for _, s := range choices {
				for _, item := range items {
					item, err = e.canonical(item)
					if err != nil {
						return nil, err
					}
					t := make(state, len(s)+1)
					for name, v := range s {
						t[name] = v
					}
					t[as.name] = item
					next = append(next, t)
				}
			}
			choices = next
		}
		if len(choices) == 0 {
			continue
		}
		for _, name := range e.module.variables {
			if !assigned[name] {
				return nil, fmt.Errorf("unconstrained variable %s; assign it or use UNCHANGED", name)
			}
		}
		for _, s := range choices {
			keep := true
			for _, g := range post {
				c := g.context
				if initial {
					c.before = s
				} else {
					c.after = s
				}
				v, err := e.eval(g.node, c)
				if err != nil {
					return nil, err
				}
				if g.bind != nil {
					*g.bind = v
					continue
				}
				yes, err := v.truth()
				if err != nil {
					return nil, err
				}
				if !yes {
					keep = false
					break
				}
			}
			if keep {
				key := s.key()
				if !unique[key] {
					if len(out) >= e.maxValues {
						return nil, fmt.Errorf("successor enumeration bound exceeded")
					}
					unique[key] = true
					out = append(out, s)
				}
			}
		}
	}
	return out, nil
}
