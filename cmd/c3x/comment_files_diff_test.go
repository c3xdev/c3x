package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// savePlanEstimate runs `c3x estimate` on a plan JSON and returns the
// path of the saved estimate, as a per-directory CI step would produce.
func savePlanEstimate(t *testing.T, endpoint, plan, project string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), project+"-cost.json")
	if msg, err := runCLI(t, "estimate", "--path", plan, "--project-name", project,
		"--pricing-endpoint", endpoint, "--no-cache", "--format", "json", "--save-baseline", out); err != nil {
		t.Fatalf("estimate %s: %v\n%s", project, err, msg)
	}
	return out
}

func writeDeletePlan(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "plan.json")
	raw := `{"resource_changes":[{"address":"aws_instance.web","type":"aws_instance","name":"web",
		"change":{"actions":["delete"],"before":{"instance_type":"m5.xlarge"},"after":null}}]}`
	if err := os.WriteFile(p, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// Estimates saved from plan JSONs carry the plan's prior state, so the
// combined comment reports the change per project and in total. All
// three plans touch the same address, aws_instance.web.
func TestCommentBodyFromFilesReportsPlanDelta(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	endpoint := flatPricing(t)

	created := savePlanEstimate(t, endpoint, writePlan(t, "null", `{"instance_type":"m5.xlarge"}`), "created")
	// flatPricing charges the same for every type: an update with no cost change.
	updated := savePlanEstimate(t, endpoint,
		writePlan(t, `{"instance_type":"m5.large"}`, `{"instance_type":"m5.xlarge"}`), "updated")
	deleted := savePlanEstimate(t, endpoint, writeDeletePlan(t), "deleted")

	body, _, err := commentBodyFromFiles([]string{created, updated, deleted}, false)
	if err != nil {
		t.Fatal(err)
	}

	// One instance at $1/hr is $730/mo. Created adds one, deleted removes
	// one, updated keeps one: baseline 2 instances, new 2 instances.
	for _, want := range []string{
		"**Monthly cost unchanged at $", "across 3 projects",
		"| Project | Baseline | New | Change |",
		"| `created` | $0.00 | $",
		"| `deleted` | $",
		"### 🟢 Added", "### 🔴 Removed",
		"<details><summary><code>created</code>: $730.00/mo (🔺 +$730.00)</summary>",
		"<details><summary><code>deleted</code>: $0.00/mo (🔻 -$730.00)</summary>",
		// A project whose cost did not move still shows what it costs.
		"<details><summary><code>updated</code>: $730.00/mo (no change)</summary>",
		"**Changed by this plan**", "**After apply**",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body is missing %q", want)
		}
	}
	// The full breakdown is there for the two projects that still have
	// the instance; the deleted one has nothing left to break down.
	if n := strings.Count(body, "| Dimension |"); n != 2 {
		t.Errorf("got %d per-resource tables, want 2", n)
	}
	if strings.Contains(body, "### 🟡 Modified") {
		t.Error("nothing was modified in cost")
	}

	// Only the increase.
	body, _, err = commentBodyFromFiles([]string{created, updated}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "**Monthly cost increased by $") || !strings.Contains(body, "(+100.0%) 📈** across 2 projects") {
		t.Errorf("want an increase headline of +100%%:\n%s", body)
	}
}

// A file with no baseline (a .tf directory estimate) next to one that
// has it: the change counts only what is known, and says so.
func TestCommentBodyFromFilesMixedBaseline(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	endpoint := flatPricing(t)
	created := savePlanEstimate(t, endpoint, writePlan(t, "null", `{"instance_type":"m5.xlarge"}`), "from-plan")
	dir := savePlanEstimate(t, endpoint, writeTF(t), "from-dir")

	body, _, err := commentBodyFromFiles([]string{created, dir}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"**Monthly cost increased by $",
		"| `from-dir` | n/a | $",
		"| n/a |",
		"1 project has no prior state to compare against",
		"<details><summary><code>from-dir</code>: $",
		"| Dimension |", // the no-baseline project keeps its absolute breakdown
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body is missing %q\n%s", want, body)
		}
	}
}
