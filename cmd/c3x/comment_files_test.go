package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/c3xdev/c3x/internal/comment"
	"github.com/c3xdev/c3x/internal/domain"
	"github.com/c3xdev/c3x/internal/render"
	"github.com/shopspring/decimal"
)

// writeEstimateFile saves a one-resource estimate the way
// `c3x estimate --format json` does. Every file uses the same resource
// address on purpose: that collision is what --estimate-file must
// survive.
func writeEstimateFile(t *testing.T, path, project, monthly string, cur domain.Currency, caveat bool) {
	t.Helper()
	m := decimal.RequireFromString(monthly)
	li := domain.LineItem{
		Dimension: "compute", Description: "Instance hours", Unit: "hours",
		Quantity: decimal.NewFromInt(730), UnitRate: m.Div(decimal.NewFromInt(730)),
		MonthlyCost: m, PriceSource: "api",
	}
	if caveat {
		li.Caveats = []domain.Caveat{{Code: domain.CaveatRegionFallback, Detail: "priced in us-east-1"}}
	}
	est := domain.NewEstimate([]domain.Cost{{
		Resource:        domain.Reference{Kind: "aws_instance", Name: "web"},
		LineItems:       []domain.LineItem{li},
		MonthlySubtotal: m,
		Currency:        cur,
	}}, cur, time.Unix(0, 0))
	est.Project = project
	raw, err := render.RenderJSON(est)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The core promise: two files whose costs share a resource address are
// both reported and both counted, instead of one replacing the other.
func TestCommentBodyFromFilesKeepsCollidingResources(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.json"), filepath.Join(dir, "b.json")
	writeEstimateFile(t, a, "envs/dev", "10.00", domain.CurrencyUSD, false)
	writeEstimateFile(t, b, "envs/prod", "32.50", domain.CurrencyUSD, true)

	body, caveats, err := commentBodyFromFiles([]string{a, b}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"**Monthly estimate: $42.50/mo** across 2 projects",
		"| `envs/dev` | 1 | $10.00 |",
		"| `envs/prod` | 1 | $32.50 |",
		"| **Total** | | **$42.50** |",
		"<details><summary><code>envs/dev</code>: $10.00/mo</summary>",
		"<details><summary><code>envs/prod</code>: $32.50/mo</summary>",
		"| `envs/prod` | `aws_instance.web` | Instance hours | priced in us-east-1 |",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body is missing %q\n%s", want, body)
		}
	}
	if n := strings.Count(body, "### 📦 `aws_instance.web`"); n != 2 {
		t.Errorf("aws_instance.web appears in %d breakdowns, want 2 (one per project)", n)
	}
	// Caveats saved in the files must reach --strict.
	if len(caveats) != 1 {
		t.Errorf("got %d caveats, want 1", len(caveats))
	}
}

func TestLoadEstimateFilesLabels(t *testing.T) {
	dir := t.TempDir()
	same1, same2 := filepath.Join(dir, "s1.json"), filepath.Join(dir, "s2.json")
	unnamed := filepath.Join(dir, "old.json")
	writeEstimateFile(t, same1, "infra", "1", domain.CurrencyUSD, false)
	writeEstimateFile(t, same2, "infra", "2", domain.CurrencyUSD, false)
	writeEstimateFile(t, unnamed, "", "3", domain.CurrencyUSD, false)

	// A glob plus an explicit repeat of one of its matches: three files,
	// not four.
	ests, err := loadEstimateFiles([]string{filepath.Join(dir, "*.json"), same1})
	if err != nil {
		t.Fatal(err)
	}
	if len(ests) != 3 {
		t.Fatalf("got %d estimates, want 3", len(ests))
	}
	seen := map[string]bool{}
	for _, e := range ests {
		if e.Project == "" {
			t.Error("an estimate has no project label")
		}
		if seen[e.Project] {
			t.Errorf("project label %q is used twice", e.Project)
		}
		seen[e.Project] = true
	}
	// Glob order is sorted: old.json, s1.json, s2.json.
	if want := filepath.ToSlash(unnamed); ests[0].Project != want {
		t.Errorf("unnamed estimate labelled %q, want its path %q", ests[0].Project, want)
	}
	if want := "infra (" + filepath.ToSlash(same1) + ")"; ests[1].Project != want {
		t.Errorf("duplicate name labelled %q, want %q", ests[1].Project, want)
	}
}

func TestLoadEstimateFilesErrors(t *testing.T) {
	dir := t.TempDir()
	usd, eur := filepath.Join(dir, "usd.json"), filepath.Join(dir, "eur.json")
	writeEstimateFile(t, usd, "a", "1", domain.CurrencyUSD, false)
	writeEstimateFile(t, eur, "b", "1", domain.CurrencyEUR, false)
	notEstimate := filepath.Join(dir, "x.txt")
	if err := os.WriteFile(notEstimate, []byte(`{"hello":1}`), 0o600); err != nil {
		t.Fatal(err)
	}

	cases := map[string]struct {
		patterns []string
		want     string
	}{
		"mixed currencies": {[]string{usd, eur}, "share a currency"},
		"empty glob":       {[]string{filepath.Join(dir, "nope-*.json")}, "matched no files"},
		"missing file":     {[]string{filepath.Join(dir, "missing.json")}, "no such file"},
		"not an estimate":  {[]string{notEstimate}, "is not `c3x estimate --format json` output"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := loadEstimateFiles(tc.patterns)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

// A body too long to post falls back to the summary: totals for every
// project, no per-resource tables.
func TestCommentBodyFromFilesFallsBackWhenTooLong(t *testing.T) {
	dir := t.TempDir()
	var files []string
	for i := 0; i < 400; i++ {
		p := filepath.Join(dir, fmt.Sprintf("e%03d.json", i))
		writeEstimateFile(t, p, "", "1", domain.CurrencyUSD, false)
		files = append(files, p)
	}
	body, _, err := commentBodyFromFiles(files, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "across 400 projects") || !strings.Contains(body, "$400.00/mo") {
		t.Errorf("fallback body lost the totals:\n%.400s", body)
	}
	if strings.Contains(body, "| Dimension |") {
		t.Error("fallback body still carries per-resource tables")
	}
	if !strings.Contains(body, "breakdown omitted") {
		t.Error("fallback body does not say the breakdown was omitted")
	}
	if len(body) > comment.MaxBodyBytes {
		t.Errorf("fallback body is %d bytes, over the %d limit", len(body), comment.MaxBodyBytes)
	}
}

func TestProjectLabel(t *testing.T) {
	if got := projectLabel(" named ", "envs/dev"); got != "named" {
		t.Errorf("explicit name: got %q", got)
	}
	if got := projectLabel("", "./envs/dev/"); got != "envs/dev" {
		t.Errorf("path default: got %q", got)
	}
	wd, _ := os.Getwd()
	if got := projectLabel("", "."); got != filepath.Base(wd) {
		t.Errorf("dot path: got %q, want %q", got, filepath.Base(wd))
	}
}
