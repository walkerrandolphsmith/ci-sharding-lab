package junit

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
)

func approx(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParsesVitestOutput(t *testing.T) {
	xml := `<?xml version="1.0" encoding="UTF-8" ?>
<testsuites name="vitest tests" tests="3">
  <testsuite name="src/lib/cart.test.ts" tests="2" time="0.3">
    <testcase classname="src/lib/cart.test.ts" name="a" time="0.1"></testcase>
    <testcase classname="src/lib/cart.test.ts" name="b" time="0.2"></testcase>
  </testsuite>
  <testsuite name="src/lib/pdf-export.test.ts" tests="1" time="9">
    <testcase classname="src/lib/pdf-export.test.ts" name="c" time="9.0"></testcase>
  </testsuite>
</testsuites>`
	got, err := Parse(strings.NewReader(xml))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].File != "src/lib/cart.test.ts" || got[1].File != "src/lib/pdf-export.test.ts" {
		t.Fatalf("unexpected files: %+v", got)
	}
	approx(t, got[0].Seconds, 0.3)
	if got[0].Tests != 2 {
		t.Fatalf("tests = %d, want 2", got[0].Tests)
	}
}

func TestParsesRSpecOutputUsingTheFileAttribute(t *testing.T) {
	xml := `<?xml version="1.0" encoding="UTF-8"?>
<testsuite name="rspec" tests="2" time="5.1">
  <testcase classname="spec.integration.csv_import_spec" name="x" file="./spec/integration/csv_import_spec.rb" time="5.0"/>
  <testcase classname="spec.integration.csv_import_spec" name="y" file="./spec/integration/csv_import_spec.rb" time="0.1"/>
</testsuite>`
	got, err := Parse(strings.NewReader(xml))
	if err != nil {
		t.Fatal(err)
	}
	want := []FileTiming{{File: "spec/integration/csv_import_spec.rb", Seconds: 5.1, Tests: 2}}
	if len(got) != 1 || got[0].File != want[0].File || got[0].Tests != 2 {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	approx(t, got[0].Seconds, 5.1)
}

func TestParsesGotestsumOutputByPackage(t *testing.T) {
	xml := `<testsuites tests="3">
  <testsuite name="internal/plan" tests="2">
    <testcase classname="internal/plan" name="TestA" time="0.010000"></testcase>
    <testcase classname="internal/plan" name="TestB" time="0.020000"></testcase>
  </testsuite>
  <testsuite name="internal/junit" tests="1">
    <testcase classname="internal/junit" name="TestC" time="3.000000"></testcase>
  </testsuite>
</testsuites>`
	got, err := Parse(strings.NewReader(xml))
	if err != nil {
		t.Fatal(err)
	}
	files := []string{got[0].File, got[1].File}
	if !reflect.DeepEqual(files, []string{"internal/junit", "internal/plan"}) {
		t.Fatalf("files = %v", files)
	}
}

func TestNestedSuitesInheritTheSuiteFile(t *testing.T) {
	xml := `<testsuites>
  <testsuite file="spec/a_spec.rb">
    <testsuite name="inner">
      <testcase name="x" time="1"/>
    </testsuite>
  </testsuite>
</testsuites>`
	got, err := Parse(strings.NewReader(xml))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].File != "spec/a_spec.rb" {
		t.Fatalf("got %+v", got)
	}
}

func TestEmptyReportHasNoFiles(t *testing.T) {
	got, err := Parse(strings.NewReader(`<testsuites tests="0"></testsuites>`))
	if err != nil || len(got) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestRejectsDocumentsThatAreNotJUnit(t *testing.T) {
	if _, err := Parse(strings.NewReader(`<html></html>`)); err == nil {
		t.Fatal("want error for <html>")
	}
	if _, err := Parse(strings.NewReader(`not xml`)); err == nil {
		t.Fatal("want error for text")
	}
}

// ARTIFICIALLY SLOW. The sleep stands in for parsing a very large report and
// gives the Go project one slow test for the lab to shard. Nothing in the
// parser needs it.
func TestArtificiallySlowLargeReport(t *testing.T) {
	time.Sleep(4 * time.Second)

	var b strings.Builder
	b.WriteString("<testsuites>")
	for i := range 500 {
		fmt.Fprintf(&b, `<testcase classname="f%d" name="t" time="0.5"/>`, i%50)
	}
	b.WriteString("</testsuites>")
	got, err := Parse(strings.NewReader(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 50 {
		t.Fatalf("files = %d, want 50", len(got))
	}
	approx(t, got[0].Seconds, 5)
}
