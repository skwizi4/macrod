// Package lint checks the exported agent files against the criteria
// C1–C12 of DATA_MAP.md where a rule needs no model (audit W46 §6, batch
// B17): headings, unexplained dashes, cut texts, dates, repetition of last
// week, size. It reads files only; it changes nothing.
package lint

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Finding is one violation: Line is 1-based, 0 for the whole file.
type Finding struct {
	File string // relative to the week's directory: "usa/monetary/current_week.md"
	Line int
	Rule string // "C7"
	Msg  string
}

func (f Finding) String() string {
	if f.Line > 0 {
		return fmt.Sprintf("%s:%d  %s  %s", f.File, f.Line, f.Rule, f.Msg)
	}
	return fmt.Sprintf("%s  %s  %s", f.File, f.Rule, f.Msg)
}

// Options are the inputs of a check besides the week's files.
type Options struct {
	// Dir holds the week's files: <region>/<agent>/*.md and
	// json/<region>/<agent>/*.json (the exchange directory or an archived
	// week of it).
	Dir string
	// PrevDir is the previous week's archive, "" or missing when there is
	// none: then the comparisons with last week are skipped.
	PrevDir string
	// Examples is the directory of the reference files (examples/).
	Examples string
	Regions  []string
	// MaxChars is export.max_file_chars: the size limit of a file.
	MaxChars int
}

// skipped are files in the agents' folders that are not exported data.
var skipped = []string{"instructions.md", "previous_report.md"}

// Run checks every .md file of the regions, in path order.
func Run(o Options) ([]Finding, error) {
	var out []Finding
	for _, region := range o.Regions {
		root := filepath.Join(o.Dir, region)
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) && path == root {
					return fs.SkipDir
				}
				return err
			}
			if d.IsDir() || filepath.Ext(path) != ".md" || slices.Contains(skipped, d.Name()) {
				return nil
			}
			rel, err := filepath.Rel(o.Dir, path)
			if err != nil {
				return err
			}
			found, err := o.file(filepath.ToSlash(rel))
			if err != nil {
				return err
			}
			out = append(out, found...)
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("lint %s: %w", region, err)
		}
	}
	return out, nil
}

// file runs the checks of one file.
func (o Options) file(rel string) ([]Finding, error) {
	b, err := os.ReadFile(filepath.Join(o.Dir, rel))
	if err != nil {
		return nil, err
	}
	doc := parse(string(b))
	var prev *document
	if o.PrevDir != "" {
		if pb, err := os.ReadFile(filepath.Join(o.PrevDir, rel)); err == nil {
			p := parse(string(pb))
			prev = &p
		}
	}
	var ref *document
	if name := exampleName(rel); name != "" && o.Examples != "" {
		if eb, err := os.ReadFile(filepath.Join(o.Examples, name)); err == nil {
			e := parse(string(eb))
			ref = &e
		}
	}
	var data any
	jsonPath := filepath.Join(o.Dir, "json", strings.TrimSuffix(rel, ".md")+".json")
	if jb, err := os.ReadFile(jsonPath); err == nil {
		if err := json.Unmarshal(jb, &data); err != nil {
			return nil, fmt.Errorf("%s: %w", jsonPath, err)
		}
	}
	var out []Finding
	add := func(line int, rule, msg string) {
		out = append(out, Finding{File: rel, Line: line, Rule: rule, Msg: msg})
	}
	checkHeadings(doc, ref, prev, add)
	checkDashes(doc, add)
	checkCut(doc, add)
	checkSurprises(doc, add)
	if data != nil {
		checkWeekendDates(data, add)
		checkPriceDates(doc, data, add)
	}
	if !isEventFile(rel) {
		checkRepeated(doc, prev, add)
	}
	checkSize(doc, o.MaxChars, add)
	return out, nil
}

// exampleName is the reference file of an exported one:
// usa/fiscal_liquidity/current_week.md → usa_fiscal_current_week.md,
// usa/master/markets_usa.md → usa_master_markets.md.
func exampleName(rel string) string {
	parts := strings.Split(rel, "/")
	if len(parts) != 3 {
		return ""
	}
	region, agent, file := parts[0], parts[1], strings.TrimSuffix(parts[2], ".md")
	agent = strings.TrimSuffix(agent, "_liquidity")
	file = strings.TrimSuffix(file, "_"+region)
	return region + "_" + agent + "_" + file + ".md"
}

// isEventFile: fomc_diff.md and ecb_diff.md are rewritten after a meeting
// only; between meetings they are the same file by design.
func isEventFile(rel string) bool { return strings.HasSuffix(rel, "_diff.md") }
