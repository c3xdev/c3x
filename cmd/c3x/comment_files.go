package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/c3xdev/c3x/internal/comment"
	"github.com/c3xdev/c3x/internal/config"
	"github.com/c3xdev/c3x/internal/domain"
	"github.com/c3xdev/c3x/internal/render"
	"github.com/spf13/cobra"
)

// resolveCommentBody produces the comment body for a forge subcommand.
// With --estimate-file it combines estimates already saved to disk and
// never parses or prices anything; otherwise it estimates --path as
// before.
func resolveCommentBody(
	cmd *cobra.Command,
	path string,
	offline bool,
	varFiles, vars []string,
	baselinePath string,
	estimateFiles []string,
	expand bool,
) (string, []domain.LabeledCaveat, error) {
	if len(estimateFiles) > 0 {
		return commentBodyFromFiles(estimateFiles, expand)
	}
	projectDir, err := resolveProjectDir(path)
	if err != nil {
		return "", nil, err
	}
	flags := map[string]any{}
	if offline {
		flags["offline"] = true
	}
	resolved, err := config.Resolve(projectDir, flags)
	if err != nil {
		return "", nil, fmt.Errorf("resolving config: %w", err)
	}
	return commentBody(cmd.Context(), path, resolved, varFiles, vars, baselinePath, expand)
}

// commentBodyFromFiles builds one comment from several saved estimates
// (`c3x estimate --format json`, one per Terraform directory). Each file
// stays its own section: the estimates are not merged into a single cost
// list, because resource addresses are only unique within a project.
func commentBodyFromFiles(patterns []string, expand bool) (string, []domain.LabeledCaveat, error) {
	ests, err := loadEstimateFiles(patterns)
	if err != nil {
		return "", nil, err
	}
	var caveats []domain.LabeledCaveat
	for _, e := range ests {
		caveats = append(caveats, e.AllCaveats()...)
	}
	return comment.FormatCommentMulti(ests, expand), caveats, nil
}

// loadEstimateFiles reads every --estimate-file value, each a path or a
// glob, in the order given (glob matches sorted). A file named twice is
// read once. Every estimate comes back with a unique, non-empty Project:
// the `project` saved in the file, or the file's path when that is
// missing (a file from an older c3x) or already taken by another file.
func loadEstimateFiles(patterns []string) ([]domain.Estimate, error) {
	paths, err := expandEstimateFiles(patterns)
	if err != nil {
		return nil, err
	}

	ests := make([]domain.Estimate, 0, len(paths))
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("--estimate-file: %w", err)
		}
		est, err := render.DecodeEstimate(raw)
		if err != nil {
			return nil, fmt.Errorf("--estimate-file %s is not `c3x estimate --format json` output: %w", p, err)
		}
		if len(ests) > 0 && est.Currency != ests[0].Currency {
			return nil, fmt.Errorf("--estimate-file %s is in %s but %s is in %s; estimates must share a currency to be totalled",
				p, est.Currency, paths[0], ests[0].Currency)
		}
		ests = append(ests, est)
	}

	// A project name shared by several files would make their sections
	// indistinguishable, so those get the file path appended, which is
	// unique after the de-duplication in expandEstimateFiles.
	count := map[string]int{}
	for _, e := range ests {
		count[e.Project]++
	}
	for i := range ests {
		file := filepath.ToSlash(paths[i])
		switch name := ests[i].Project; {
		case name == "":
			ests[i].Project = file
		case count[name] > 1:
			ests[i].Project = name + " (" + file + ")"
		}
	}
	return ests, nil
}

// expandEstimateFiles turns the --estimate-file values into a list of
// distinct files. A value with glob characters must match something: a
// pattern that matches nothing is a broken pipeline, not an empty
// comment.
func expandEstimateFiles(patterns []string) ([]string, error) {
	var paths []string
	seen := map[string]bool{}
	for _, pat := range patterns {
		matches := []string{pat}
		if strings.ContainsAny(pat, "*?[") {
			m, err := filepath.Glob(pat)
			if err != nil {
				return nil, fmt.Errorf("--estimate-file %q: %w", pat, err)
			}
			if len(m) == 0 {
				return nil, fmt.Errorf("--estimate-file %q matched no files", pat)
			}
			matches = m
		}
		for _, m := range matches {
			key := m
			if abs, err := filepath.Abs(m); err == nil {
				key = abs
			}
			if !seen[key] {
				seen[key] = true
				paths = append(paths, m)
			}
		}
	}
	return paths, nil
}

// addEstimateFileFlag registers --estimate-file on a forge subcommand.
// It replaces estimating --path, so the flags that only steer that
// estimate are rejected alongside it rather than silently ignored.
func addEstimateFileFlag(cmd *cobra.Command, files *[]string) {
	cmd.Flags().StringArrayVar(files, "estimate-file", nil,
		"saved 'c3x estimate --format json' output to post instead of estimating --path "+
			"(repeatable; globs accepted). Several files become one comment: a combined total, "+
			"a row per project, and each project's breakdown. Projects are labelled by the "+
			"file's \"project\" (see 'c3x estimate --project-name')")
	for _, other := range []string{"path", "baseline", "var", "var-file", "offline"} {
		cmd.MarkFlagsMutuallyExclusive("estimate-file", other)
	}
}
