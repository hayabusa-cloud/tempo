// ©Robin He and Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package main_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestResponseAndRecurrence(t *testing.T) {
	const prefix = "Init == x = 0\nNext == (x = 0 /\\ x' = 1) \\/ (x = 1 /\\ x' = 2)\nSpec == Init /\\ [][Next]_vars /\\ WF_vars(Next)\n"
	for _, tc := range []struct{ name, property, status string }{
		{"past response", "[](x = 2 => <>(x = 1))", "violation"},
		{"response now", "[](x = 1 => <>(x = 1))", "ok"},
		{"later response", "[](x = 1 => <>(x = 2))", "ok"},
		{"unreachable trigger", "[](x = 3 => <>(x = 4))", "ok"},
		{"recurrence after one response", "[]<>(x = 1)", "violation"},
		{"persistent goal", "[]<>(x = 2)", "ok"},
		{"always goal", "[]<>TRUE", "ok"},
		{"never goal", "[]<>FALSE", "violation"},
		{"invalid trigger", "[](x + 1 => <>TRUE)", "not_checked"},
		{"invalid goal", "[](TRUE => <>(x + 1))", "not_checked"},
		{"temporal trigger", "[]((<>TRUE) => <>TRUE)", "not_checked"},
		{"nested goal", "[](TRUE => <>[]TRUE)", "not_checked"},
		{"eventually always", "<>[]TRUE", "not_checked"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := model(t, scalar(prefix+"P == "+tc.property), "SPECIFICATION Spec\nPROPERTY P")
			if r.Status != tc.status {
				t.Fatalf("got %+v, want %s", r, tc.status)
			}
			if tc.name == "past response" || tc.name == "recurrence after one response" {
				c := r.Counterexample
				if c == nil || c.Trigger == nil || *c.Trigger != 2 || len(c.Stem) != 3 {
					t.Fatalf("missing the unrestricted prefix before the trigger: %+v", r)
				}
				for i, state := range c.Stem {
					x, err := state["x"].(json.Number).Int64()
					if err != nil || x != int64(i) {
						t.Fatalf("wrong prefix: %v", c.Stem)
					}
				}
				for _, state := range c.Cycle {
					if state["x"] != json.Number("2") {
						t.Fatalf("goal appeared after the trigger: %v", c.Cycle)
					}
				}
			}
		})
	}
	aliases := prefix + "Q == x = 2\nEventuallyQ == <>Q\nImplication == x = 1 => EventuallyQ\nP == []Implication\nR == []EventuallyQ"
	if r := model(t, scalar(aliases), "SPECIFICATION Spec\nPROPERTIES P R"); r.Status != "ok" || len(r.Checked) != 2 {
		t.Fatalf("property aliases failed: %+v", r)
	}
	multiple := strings.Replace(prefix, "Init == x = 0", "Init == x \\in {0,3}", 1)
	if r := model(t, scalar(multiple+"P == [](x = 3 => <>(x = 2))"), "SPECIFICATION Spec\nPROPERTY P"); r.Status != "violation" {
		t.Fatalf("missed another initial state's request: %+v", r)
	}
}

func TestService(t *testing.T) {
	for _, tc := range []struct {
		name, status, property string
		edges                  int
	}{
		{"Service", "ok", "", 14}, {"Handoff", "ok", "", 13},
		{"Owner", "violation", "Response", 14}, {"Starved", "violation", "Recurring", 14},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := invoke(t, "-config", "../../spec/"+tc.name+".cfg", "../../spec/Service.tla")
			if r.Status != tc.status || r.States != 6 || r.Transitions != tc.edges || !r.Complete {
				t.Fatalf("unexpected service result: %+v", r)
			}
			if tc.property != "" && (r.Counterexample == nil || r.Counterexample.Property != tc.property) {
				t.Fatalf("missing expected witness: %+v", r)
			}
		})
	}
}

func TestProofOutput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Service.lean")
	r := invoke(t, "-proof", path, "-config", "../../spec/Service.cfg", "../../spec/Service.tla")
	if r.Status != "ok" || r.Proof != path {
		t.Fatalf("proof output failed: %+v", r)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{"import Tempo", "Module SHA-256:", "Configuration SHA-256:", "certificate_1.Valid model", "Tempo.Response", "Tempo.InfinitelyOften", "collectAxioms"} {
		if !strings.Contains(string(data), required) {
			t.Fatalf("missing proof content %q", required)
		}
	}
	for _, source := range []struct{ name, label string }{{"Service.tla", "Module"}, {"Service.cfg", "Configuration"}} {
		input, err := os.ReadFile(filepath.Join("../../spec", source.name))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), fmt.Sprintf("%s SHA-256: %x", source.label, sha256.Sum256(input))) {
			t.Fatalf("incorrect source identity for %s", source.name)
		}
	}
	if r := invoke(t, "-proof", path, "-config", "../../spec/Service.cfg", "../../spec/Service.tla"); r.Status != "not_checked" || !strings.Contains(r.Error, "file exists") {
		t.Fatalf("existing proof was overwritten: %+v", r)
	}
	still, err := os.ReadFile(path)
	if err != nil || string(still) != string(data) {
		t.Fatal("existing proof content changed")
	}
	for _, cfg := range []string{"Owner", "Starved"} {
		absent := filepath.Join(t.TempDir(), "Absent.lean")
		if r := invoke(t, "-proof", absent, "-config", "../../spec/"+cfg+".cfg", "../../spec/Service.tla"); r.Status != "violation" || r.Proof != "" {
			t.Fatalf("violation produced positive proof: %+v", r)
		}
		if _, err := os.Stat(absent); !os.IsNotExist(err) {
			t.Fatal("violation wrote proof output")
		}
	}
	if r := invoke(t, "-proof", filepath.Join(t.TempDir(), "missing", "Proof.lean"), "-config", "../../spec/Service.cfg", "../../spec/Service.tla"); r.Status != "not_checked" {
		t.Fatalf("unwritable proof reported success: %+v", r)
	}

	source := scalar(`Init == x = 0
Next == x' = 1
Spec == Init /\ [][Next]_vars
P == TRUE`)
	const config = "SPECIFICATION Spec\nINVARIANT P"
	requireRejected(t, source, "SPECIFICATION Spec")
	r = requireRejected(t, source, config, "-max-states", "1")
	if r.Complete || r.States != 1 || !strings.Contains(r.Error, "state bound 1 exhausted") {
		t.Fatalf("expected exhaustion after one state: %+v", r)
	}

	twoStates := filepath.Join(t.TempDir(), "TwoStates.lean")
	r = model(t, source, config, "-max-states", "2", "-proof", twoStates)
	if r.Status != "ok" || !r.Complete || r.States != 2 || r.Proof != twoStates {
		t.Fatalf("expected a proof at the exact state bound: %+v", r)
	}
	if info, err := os.Stat(twoStates); err != nil || info.Size() == 0 {
		t.Fatalf("expected a nonempty proof file, stat: %v", err)
	}
}

// Each kernel test runs one Lean process. The harness discovers these
// top-level tests with -test.list and gives each a separate timeout.
func kernelPath(t *testing.T, name string) string {
	t.Helper()
	if os.Getenv("TEMPO_CHECK_LEAN") != "1" {
		t.Skip("run ./verify.sh certificates for kernel validation")
	}
	return filepath.Join(t.TempDir(), name+".lean")
}

func checkKernel(t *testing.T, path, rejection string) {
	t.Helper()
	proofRoot, err := filepath.Abs("../../proofs")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	defer cancel()
	// The harness has already built the standalone Tempo library. Load
	// it directly so each artifact needs only one Lean invocation.
	cmd := exec.CommandContext(ctx, filepath.Join(proofRoot, "run.sh"), "lean", path)
	cmd.Env = append(os.Environ(), "LEAN_PATH="+filepath.Join(proofRoot, ".lake", "build", "lib", "lean"))
	cmd.Dir = proofRoot
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if rejection == "" {
		if err != nil {
			t.Fatalf("kernel check: %v\n%s", err, out)
		}
		return
	}
	exit, ok := err.(*exec.ExitError)
	if ctx.Err() != nil || !ok || exit.ExitCode() != 1 || !strings.Contains(string(out), rejection) {
		t.Fatalf("expected %q, got %v\n%s", rejection, err, out)
	}
}

func checkModelCertificate(t *testing.T, config, module string) {
	t.Helper()
	path := kernelPath(t, config)
	if r := invoke(t, "-proof", path, "-config", "../../spec/"+config+".cfg", "../../spec/"+module+".tla"); r.Status != "ok" {
		t.Fatal(r)
	}
	checkKernel(t, path, "")
}

func TestKernelCertificatesProgress(t *testing.T) { checkModelCertificate(t, "Progress", "Lifetime") }
func TestKernelCertificatesService(t *testing.T)  { checkModelCertificate(t, "Service", "Service") }
func TestKernelCertificatesHandoff(t *testing.T)  { checkModelCertificate(t, "Handoff", "Service") }

func controlCertificate(t *testing.T) string {
	t.Helper()
	path := kernelPath(t, "Control")
	const body = "Init == x = 0\nNext == x < 2 /\\ x' = x + 1\nSpec == Init /\\ [][Next]_vars /\\ WF_vars(Next)\nP == <>(x = 2)"
	if r := model(t, scalar(body), "SPECIFICATION Spec\nPROPERTY P", "-proof", path); r.Status != "ok" {
		t.Fatal(r)
	}
	return path
}

func TestKernelCertificatesValid(t *testing.T) {
	checkKernel(t, controlCertificate(t), "")
}

func rejectControl(t *testing.T, old, replacement, rejection string) {
	t.Helper()
	data, err := os.ReadFile(controlCertificate(t))
	if err != nil {
		t.Fatal(err)
	}
	bad := strings.Replace(string(data), old, replacement, 1)
	if bad == string(data) {
		t.Fatalf("control did not alter the artifact: %s", old)
	}
	path := filepath.Join(t.TempDir(), "Invalid.lean")
	if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
		t.Fatal(err)
	}
	checkKernel(t, path, rejection)
}

const disproved = "error: Tactic `decide` proved that the proposition"

func TestKernelCertificatesMissingRegion(t *testing.T) {
	rejectControl(t, "region := fun i => (branch i.val 1 true (branch i.val 2 true false))", "region := fun _ => false", disproved)
}

func TestKernelCertificatesIncreasingRank(t *testing.T) {
	rejectControl(t, "rank := fun i => (branch i.val 1 1 0)", "rank := fun i => (branch i.val 1 0 1)", disproved)
}

func TestKernelCertificatesDisabledBlocker(t *testing.T) {
	rejectControl(t, "blocker := fun _ => 0", "blocker := fun _ => 7", disproved)
}

func TestKernelCertificatesAssumedValidity(t *testing.T) {
	rejectControl(t, "theorem valid_0 : certificate_0.Valid model := by\n  apply Tempo.of_checkFinite\n  decide +kernel",
		"axiom valid_0 : certificate_0.Valid model", "error: Unapproved axiom TempoCheck.valid_0")
}
