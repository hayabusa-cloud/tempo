// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package tempo_test

import (
	"testing"

	"code.hybscloud.com/tempo"
)

var summaryResult tempo.Pair[bool, bool]

func BenchmarkSummaryProduct(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		p := tempo.Both(request{Origin: origin, Deadline: deadline}, loan{})
		for _, e := range lifetimeTrace {
			p = p.Step(e)
			o := p.Observe()
			summaryResult = tempo.Pair[bool, bool]{Left: o.Left.Complete, Right: o.Right.Returned}
		}
	}
}

func BenchmarkSummaryDirect(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		app, resource := request{Origin: origin, Deadline: deadline}, (loan{})
		for _, e := range lifetimeTrace {
			app, resource = app.Step(e), resource.Step(e)
			summaryResult = tempo.Pair[bool, bool]{Left: app.Observe().Complete, Right: resource.Observe().Returned}
		}
	}
}

func BenchmarkSummaryCompact(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		var s summary
		for _, e := range lifetimeTrace {
			s = s.Step(e)
			summaryResult = s.Observe()
		}
	}
}

func TestSummaryTrace(t *testing.T) {
	p := tempo.Both(request{Origin: origin, Deadline: deadline}, loan{})
	var s summary
	for _, e := range lifetimeTrace {
		p, s = p.Step(e), s.Step(e)
		o := p.Observe()
		if got := s.Observe(); got.Left != o.Left.Complete || got.Right != o.Right.Returned {
			t.Fatalf("after %d: summary %v, full state %v", e, got, o)
		}
	}
	if n := testing.AllocsPerRun(1000, func() {
		var s summary
		for _, e := range lifetimeTrace {
			s = s.Step(e)
			summaryResult = s.Observe()
		}
	}); n != 0 {
		t.Fatalf("compact summary allocated %g times per trace", n)
	}
}
