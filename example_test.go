// ©Robin He and Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package tempo_test

import (
	"fmt"

	"code.hybscloud.com/tempo"
)

type event uint8

const (
	cancel event = iota
	complete
	settle
	returnLoan
	move
	tick
	invalid event = 255
)

// This bounded clock is model input, not an elapsed-time measurement.
const (
	origin   = 0
	deadline = 2
	maxTime  = 3
)

type request struct {
	Cancelled, Complete, Expired, Rejected bool
	Now, Origin, Deadline, Owner           int
}

func (r request) Observe() request { return r }

func (r request) Step(e event) request {
	switch e {
	case cancel:
		r.Cancelled = true
	case complete:
		r.Complete = true
	case move:
		r.Owner = 1
	case tick:
		if r.Now < maxTime {
			r.Now++
		}
		r.Expired = r.Expired || (!r.Complete && r.Now > r.Deadline)
	case settle, returnLoan:
	default:
		r.Rejected = true
	}
	return r
}

type loan struct {
	Settled, Returned, Rejected bool
	Custodian                   int
}

func (l loan) Observe() loan { return l }

func (l loan) Step(e event) loan {
	switch e {
	case settle:
		l.Settled = true
	case returnLoan:
		if l.Settled {
			l.Returned = true
		} else {
			l.Rejected = true
		}
	case cancel, complete, move, tick:
	default:
		l.Rejected = true
	}
	return l
}

// The request can finish while the operation still holds a borrowed buffer.
func ExampleBoth() {
	state := tempo.Both(request{Origin: origin, Deadline: deadline}, loan{})
	state = state.Step(cancel)
	state = state.Step(complete)
	o := state.Observe()
	fmt.Println(o.Left.Complete, o.Right.Returned)

	// Once the operation settles, the owner can return the buffer.
	state = state.Step(settle)
	state = state.Step(returnLoan)
	o = state.Observe()
	fmt.Println(o.Left.Complete, o.Right.Returned)
	// Output:
	// true false
	// true true
}

// Step leaves its receiver unchanged. Try the same return before and after
// settlement without returning a real buffer on either path.
func ExampleProduct_Step() {
	state := tempo.Both(request{Origin: origin, Deadline: deadline}, loan{})
	done := state.Step(cancel).Step(complete)
	settled := done.Step(settle)

	early := done.Step(returnLoan).Observe().Right
	late := settled.Step(returnLoan).Observe().Right
	fmt.Println(early.Rejected, early.Returned)
	fmt.Println(late.Rejected, late.Returned)
	// Output:
	// true false
	// false true
}

// Parts lets a loop step each concrete state over the same events.
func ExampleProduct_Parts() {
	r := tempo.Both(request{Origin: origin, Deadline: deadline}, loan{})
	app, resource := r.Parts()
	for _, e := range []event{cancel, complete, settle, returnLoan} {
		app, resource = app.Step(e), resource.Step(e)
	}
	r = tempo.Both(app, resource)
	o := r.Observe()
	fmt.Println(o.Left.Complete, o.Right.Settled, o.Right.Returned)
	// Output: true true true
}

// Keep completion separately from the loan's three phases. Zero means
// pending with an outstanding loan. Rejections are outside this observation.
type summary uint8

const (
	completed summary = 1
	settled   summary = 2
	returned  summary = 4
)

func (s summary) Step(e event) summary {
	switch e {
	case complete:
		s |= completed
	case settle:
		if s&returned == 0 {
			s |= settled
		}
	case returnLoan:
		if s&settled != 0 {
			s = s&completed | returned
		}
	}
	return s
}

func (s summary) Observe() tempo.Pair[bool, bool] {
	return tempo.Pair[bool, bool]{Left: s&completed != 0, Right: s&returned != 0}
}

// A caller displaying just completion and return still needs the settlement
// distinction. The same next event separates two currently equal answers.
func ExampleResidual() {
	var initial summary
	before := initial.Step(complete)
	after := before.Step(settle)
	fmt.Println(before.Observe() == after.Observe())
	fmt.Println(before.Step(returnLoan).Observe())
	fmt.Println(after.Step(returnLoan).Observe())
	// Output:
	// true
	// {true false}
	// {true true}
}

const admit event = tick + 1

type notice struct {
	generation uint8
	kind       event
}

type receipt struct {
	generation uint8
	released   bool
}

func (r receipt) Step(n notice) receipt {
	switch n.kind {
	case admit:
		if r.released && r.generation == 0 && n.generation == 1 {
			return receipt{generation: 1}
		}
	case settle:
		if r.generation == n.generation {
			r.released = true
		}
	}
	return r
}

func (r receipt) Observe() bool { return r.released }

// This example reuses one slot once. A tick represents elapsed time
// without a notification. Only the matching settlement releases a loan.
func ExampleResidual_generation() {
	var r receipt
	old := notice{0, settle}
	r = r.Step(old).Step(notice{1, admit})
	r = r.Step(notice{1, tick}).Step(old) // delayed duplicate
	fmt.Println(r.Observe())
	current := notice{1, settle}
	r = r.Step(current).Step(current)
	fmt.Println(r.Observe())
	// Output:
	// false
	// true
}
