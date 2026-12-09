// Package junit turns JUnit XML into per-file durations.
//
// Each test runner writes JUnit a little differently, so a test case is
// mapped to its file (the unit the shard planner splits) like this:
//
//  1. the test case's file attribute (RSpec writes "./spec/foo_spec.rb")
//  2. the enclosing test suite's file attribute
//  3. the test case's classname (Vitest writes the file path, gotestsum
//     with --junitfile-testcase-classname=relative writes the package path)
//
// A leading "./" is removed so every runner produces the same key format.
package junit

import (
	"encoding/xml"
	"fmt"
	"io"
	"slices"
	"strings"
)

// FileTiming is the total time of all test cases in one file.
type FileTiming struct {
	File    string  `json:"file"`
	Seconds float64 `json:"seconds"`
	Tests   int     `json:"tests"`
}

type testcase struct {
	Classname string  `xml:"classname,attr"`
	File      string  `xml:"file,attr"`
	Time      float64 `xml:"time,attr"`
}

type testsuite struct {
	File      string      `xml:"file,attr"`
	Testcases []testcase  `xml:"testcase"`
	Suites    []testsuite `xml:"testsuite"`
}

type document struct {
	XMLName   xml.Name
	File      string      `xml:"file,attr"`
	Testcases []testcase  `xml:"testcase"`
	Suites    []testsuite `xml:"testsuite"`
}

// Parse reads a JUnit document (<testsuites> or a single <testsuite>) and
// returns durations per file, sorted by file name.
func Parse(r io.Reader) ([]FileTiming, error) {
	var doc document
	if err := xml.NewDecoder(r).Decode(&doc); err != nil {
		return nil, fmt.Errorf("parse junit: %w", err)
	}
	if doc.XMLName.Local != "testsuites" && doc.XMLName.Local != "testsuite" {
		return nil, fmt.Errorf("parse junit: unexpected root element <%s>", doc.XMLName.Local)
	}

	totals := map[string]*FileTiming{}
	var walk func(suiteFile string, cases []testcase, suites []testsuite)
	walk = func(suiteFile string, cases []testcase, suites []testsuite) {
		for _, c := range cases {
			key := normalize(firstNonEmpty(c.File, suiteFile, c.Classname))
			if key == "" {
				continue
			}
			ft, ok := totals[key]
			if !ok {
				ft = &FileTiming{File: key}
				totals[key] = ft
			}
			ft.Seconds += c.Time
			ft.Tests++
		}
		for _, s := range suites {
			walk(firstNonEmpty(s.File, suiteFile), s.Testcases, s.Suites)
		}
	}
	walk(doc.File, doc.Testcases, doc.Suites)

	out := make([]FileTiming, 0, len(totals))
	for _, ft := range totals {
		out = append(out, *ft)
	}
	slices.SortFunc(out, func(a, b FileTiming) int { return strings.Compare(a.File, b.File) })
	return out, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func normalize(path string) string {
	path = strings.TrimSpace(path)
	for strings.HasPrefix(path, "./") {
		path = strings.TrimPrefix(path, "./")
	}
	return path
}
