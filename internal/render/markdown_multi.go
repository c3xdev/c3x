package render

import (
	"fmt"
	"html"
	"strings"

	"github.com/c3xdev/c3x/internal/domain"
	"github.com/shopspring/decimal"
)

// MultiCommentOptions tunes [RenderMarkdownMultiComment].
type MultiCommentOptions struct {
	// Expand opens every per-project breakdown instead of collapsing it.
	Expand bool
	// SummaryOnly drops the per-project breakdowns and the caveat table,
	// keeping the headline, the per-project totals and the caveat count.
	// It is the fallback for a body a forge would reject as too long.
	SummaryOnly bool
}

// RenderMarkdownMultiComment is the PR/MR comment for several estimates
// at once (a monorepo PR touching many Terraform directories): the
// combined monthly total, one row per project, and each project's
// per-resource breakdown in its own collapsible block.
//
// The estimates are never merged into one cost list. Resource addresses
// are only unique inside a project (every directory can declare its own
// aws_instance.web), so each estimate keeps its costs under its own
// Project label, which the caller must have made unique and non-empty.
// All estimates must share a currency; the first one's is used.
func RenderMarkdownMultiComment(ests []domain.Estimate, opts MultiCommentOptions) string {
	for _, e := range ests {
		if e.Baseline != nil {
			return renderMarkdownMultiDiff(ests, opts)
		}
	}
	var b strings.Builder
	b.WriteString(commentHeading)
	if len(ests) == 0 {
		b.WriteString("_No estimates to report._\n")
		return b.String()
	}
	sym := ests[0].Currency.Symbol()

	total := decimal.Zero
	for _, e := range ests {
		total = total.Add(e.ProjectTotal)
	}
	noun := "projects"
	if len(ests) == 1 {
		noun = "project"
	}
	fmt.Fprintf(&b, "**Monthly estimate: %s%s/mo** across %d %s\n\n",
		sym, total.StringFixed(2), len(ests), noun)

	b.WriteString("| Project | Priced resources | Monthly |\n|---|---:|---:|\n")
	type section struct {
		label  string
		total  decimal.Decimal
		tables string
	}
	var sections []section
	for _, e := range ests {
		tables, priced := markdownCostTables(e)
		fmt.Fprintf(&b, "| %s | %d | %s%s |\n",
			projectCell(e.Project), priced, sym, e.ProjectTotal.StringFixed(2))
		if priced > 0 {
			sections = append(sections, section{e.Project, e.ProjectTotal, tables})
		}
	}
	if len(ests) > 1 {
		fmt.Fprintf(&b, "| **Total** | | **%s%s** |\n", sym, total.StringFixed(2))
	}

	if opts.SummaryOnly {
		b.WriteString("\n_Per-resource breakdown omitted: the full comment would exceed the size limit for a comment._\n")
	} else {
		open := ""
		if opts.Expand {
			open = " open"
		}
		for _, s := range sections {
			// Blank lines around the tables are required for the markdown
			// inside <details> to render.
			fmt.Fprintf(&b, "\n<details%s><summary><code>%s</code>: %s%s/mo</summary>\n\n",
				open, html.EscapeString(oneLine(s.label)), sym, s.total.StringFixed(2))
			b.WriteString(s.tables)
			b.WriteString("</details>\n")
		}
	}

	b.WriteString(multiCaveatsMarkdown(ests, opts.SummaryOnly))
	return b.String()
}

// renderMarkdownMultiDiff is the combined comment when at least one
// estimate knows its cost before the change (it was saved from a plan
// JSON). It leads with the total change, as the single-project diff
// comment does, then one Baseline / New / Change row per project. Each
// project's section lists its Added / Modified / Removed resources, if
// any, followed by the full per-resource breakdown after apply.
//
// A project with no baseline (estimated from a .tf directory, or saved by
// an older c3x) cannot say how it changed. It is still listed and counted
// in the new total, with its absolute breakdown, and a note says the
// change excludes it.
func renderMarkdownMultiDiff(ests []domain.Estimate, opts MultiCommentOptions) string {
	sym := ests[0].Currency.Symbol()
	type row struct {
		est     domain.Estimate // post-apply side
		diff    *domain.Diff    // nil when the project has no baseline
		details string
	}
	rows := make([]row, 0, len(ests))
	newTotal, baseTotal, change := decimal.Zero, decimal.Zero, decimal.Zero
	unknown := 0
	for _, e := range ests {
		r := row{est: e.PostApply()}
		newTotal = newTotal.Add(r.est.ProjectTotal)
		// Every project keeps its full per-resource breakdown, changed or
		// not: a reviewer still wants to see what the project costs.
		tables, priced := markdownCostTables(r.est)
		if priced > 0 {
			r.details = tables
		}
		if e.Baseline != nil {
			d := domain.ComputeDiff(*e.Baseline, r.est)
			r.diff = &d
			if groups := markdownDiffGroups(d); groups != "" {
				// What changed comes first; the breakdown of everything
				// that will exist after apply follows under its own label.
				if r.details != "" {
					r.details = "**After apply**\n\n" + r.details
				}
				r.details = "**Changed by this plan**\n\n" + groups + r.details
			}
			baseTotal = baseTotal.Add(d.BaselineTotal)
			change = change.Add(d.TotalDelta)
		} else {
			unknown++
		}
		rows = append(rows, r)
	}

	var b strings.Builder
	b.WriteString(commentHeading)
	noun := "projects"
	if len(ests) == 1 {
		noun = "project"
	}
	pct := ""
	if !baseTotal.IsZero() && !change.IsZero() {
		p := change.Div(baseTotal).Mul(decimal.NewFromInt(100))
		sign := "+"
		if p.IsNegative() {
			sign = "-"
		}
		pct = fmt.Sprintf(" (%s%s%%)", sign, p.Abs().StringFixed(1))
	}
	switch {
	case change.IsPositive():
		fmt.Fprintf(&b, "**Monthly cost increased by %s%s%s 📈** across %d %s\n\n",
			sym, change.StringFixed(2), pct, len(ests), noun)
	case change.IsNegative():
		fmt.Fprintf(&b, "**Monthly cost decreased by %s%s%s 📉** across %d %s\n\n",
			sym, change.Abs().StringFixed(2), pct, len(ests), noun)
	default:
		fmt.Fprintf(&b, "**Monthly cost unchanged at %s%s/mo** across %d %s\n\n",
			sym, newTotal.StringFixed(2), len(ests), noun)
	}

	b.WriteString("| Project | Baseline | New | Change |\n|---|---:|---:|---:|\n")
	for _, r := range rows {
		base, delta := "n/a", "n/a"
		if r.diff != nil {
			base = sym + r.diff.BaselineTotal.StringFixed(2)
			delta = signedWithIndicator(sym, r.diff.TotalDelta.StringFixed(2))
		}
		fmt.Fprintf(&b, "| %s | %s | %s%s | %s |\n",
			projectCell(r.est.Project), base, sym, r.est.ProjectTotal.StringFixed(2), delta)
	}
	if len(ests) > 1 {
		// With a project of unknown baseline the baseline column does not
		// add up to anything meaningful, so its total is left out.
		base := "**" + sym + baseTotal.StringFixed(2) + "**"
		if unknown > 0 {
			base = ""
		}
		fmt.Fprintf(&b, "| **Total** | %s | **%s%s** | **%s** |\n",
			base, sym, newTotal.StringFixed(2), signedWithIndicator(sym, change.StringFixed(2)))
	}
	if unknown > 0 {
		verb := "projects have"
		if unknown == 1 {
			verb = "project has"
		}
		fmt.Fprintf(&b, "\n_%d %s no prior state to compare against (not estimated from a plan JSON), "+
			"so the change above leaves it out; its full cost is in **New**._\n", unknown, verb)
	}

	if opts.SummaryOnly {
		b.WriteString("\n_Per-resource breakdown omitted: the full comment would exceed the size limit for a comment._\n")
	} else {
		open := ""
		if opts.Expand {
			open = " open"
		}
		for _, r := range rows {
			if r.details == "" {
				continue
			}
			headline := sym + r.est.ProjectTotal.StringFixed(2) + "/mo"
			if r.diff != nil {
				if r.diff.TotalDelta.IsZero() {
					headline += " (no change)"
				} else {
					headline += " (" + signedWithIndicator(sym, r.diff.TotalDelta.StringFixed(2)) + ")"
				}
			}
			fmt.Fprintf(&b, "\n<details%s><summary><code>%s</code>: %s</summary>\n\n",
				open, html.EscapeString(oneLine(r.est.Project)), headline)
			b.WriteString(r.details)
			b.WriteString("</details>\n")
		}
	}

	post := make([]domain.Estimate, len(rows))
	for i, r := range rows {
		post[i] = r.est
	}
	b.WriteString(multiCaveatsMarkdown(post, opts.SummaryOnly))
	return b.String()
}

// multiCaveatsMarkdown is [caveatsMarkdown] for several estimates: the
// same summary line over all of them, and a table that says which
// project each caveat belongs to.
func multiCaveatsMarkdown(ests []domain.Estimate, summaryOnly bool) string {
	var all []domain.LabeledCaveat
	for _, e := range ests {
		all = append(all, e.AllCaveats()...)
	}
	if len(all) == 0 {
		return ""
	}
	var b strings.Builder
	noun := "caveats"
	if len(all) == 1 {
		noun = "caveat"
	}
	fmt.Fprintf(&b, "\n> ⚠️ **%d %s:** parts of this estimate rest on assumptions (%s), so it may misstate the real cost.\n", len(all), noun, caveatKinds(all))
	if summaryOnly {
		return b.String()
	}
	b.WriteString("\n<details><summary>Caveats</summary>\n\n| Project | Resource | Line | Caveat |\n|---|---|---|---|\n")
	for _, e := range ests {
		for _, c := range e.AllCaveats() {
			line := c.Line
			if line == "" {
				line = "—"
			}
			fmt.Fprintf(&b, "| %s | `%s` | %s | %s |\n",
				projectCell(e.Project), c.Resource.Label(), escapeCell(line), escapeCell(c.Detail))
		}
	}
	b.WriteString("\n</details>\n")
	return b.String()
}

// projectCell renders a project label as an inline-code table cell. The
// label is user-supplied (--project-name or a path), so anything that
// could end the code span or the cell is neutralised.
func projectCell(label string) string {
	return "`" + escapeMD(strings.ReplaceAll(oneLine(label), "`", "'")) + "`"
}

// oneLine folds a label onto a single line.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
