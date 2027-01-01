package diff

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func summarize(comparison Comparison) []string {
	var out []string
	for _, hunk := range comparison.File.Hunks {
		for _, line := range hunk.Lines {
			prefix := map[LineKind]string{Context: " ", Add: "+", Delete: "-"}[line.Kind]
			out = append(out, prefix+line.Text)
		}
	}
	return out
}

func TestCompare(test *testing.T) {
	for _, testCase := range []struct {
		name              string
		before, after     []string
		ignoreIndentation bool
		want              []string
		identical         bool
	}{
		{name: "same", before: []string{"a", "b"}, after: []string{"a", "b"}, want: []string{" a", " b"}, identical: true},
		{name: "changed middle", before: []string{"a", "b", "c"}, after: []string{"a", "x", "c"}, want: []string{" a", "-b", "+x", " c"}},
		{name: "added line", before: []string{"a", "c"}, after: []string{"a", "b", "c"}, want: []string{" a", "+b", " c"}},
		{name: "removed line", before: []string{"a", "b", "c"}, after: []string{"a", "c"}, want: []string{" a", "-b", " c"}},
		{name: "indentation matters by default", before: []string{"\ta"}, after: []string{"    a"}, want: []string{"-\ta", "+    a"}},
		{name: "indentation ignored", before: []string{"\ta", "\tb"}, after: []string{"    a", "    c"}, ignoreIndentation: true, want: []string{" " + "    a", "-\tb", "+    c"}},
		{name: "only re-indented is identical", before: []string{"\ta"}, after: []string{"    a"}, ignoreIndentation: true, want: []string{"     a"}, identical: true},
		{name: "common lines at both ends come from after", before: []string{"\ta", "\tb", "\tc"}, after: []string{"  a", "  x", "  c"}, ignoreIndentation: true, want: []string{"   a", "-\tb", "+  x", "   c"}},
		{name: "both empty", want: nil, identical: true},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			comparison, err := Compare(Text{Path: "old.go", FirstLine: 1, Lines: testCase.before}, Text{Path: "new.go", FirstLine: 1, Lines: testCase.after}, testCase.ignoreIndentation)
			if err != nil {
				test.Fatal(err)
			}
			if difference := cmp.Diff(testCase.want, summarize(comparison)); difference != "" {
				test.Errorf("lines (-want +got):\n%s", difference)
			}
			if comparison.Identical != testCase.identical {
				test.Errorf("Identical = %v, want %v", comparison.Identical, testCase.identical)
			}
			if comparison.File.NewPath != "new.go" || comparison.File.OldPath != "old.go" {
				test.Errorf("paths = %q, %q", comparison.File.OldPath, comparison.File.NewPath)
			}
		})
	}
}

func TestCompareLineNumbers(test *testing.T) {
	comparison, err := Compare(Text{Path: "a", FirstLine: 1, Lines: []string{"x", "y", "z"}}, Text{Path: "b", FirstLine: 1, Lines: []string{"x", "z", "w"}}, false)
	if err != nil {
		test.Fatal(err)
	}
	type numbers struct{ Old, New int }
	var got []numbers
	for _, line := range comparison.File.Hunks[0].Lines {
		got = append(got, numbers{line.Old, line.New})
	}
	want := []numbers{{1, 1}, {2, 0}, {3, 2}, {0, 3}}
	if difference := cmp.Diff(want, got); difference != "" {
		test.Errorf("numbers (-want +got):\n%s", difference)
	}
	hunk := comparison.File.Hunks[0]
	if hunk.OldLines != 3 || hunk.NewLines != 3 {
		test.Errorf("hunk counts = %d, %d; want 3, 3", hunk.OldLines, hunk.NewLines)
	}
}

func TestCompareTooLarge(test *testing.T) {
	before := strings.Split(strings.Repeat("a\n", 3000), "\n")
	after := strings.Split(strings.Repeat("b\n", 3000), "\n")
	if _, err := Compare(Text{Path: "a", FirstLine: 1, Lines: before}, Text{Path: "b", FirstLine: 1, Lines: after}, false); !errors.Is(err, ErrCompareTooLarge) {
		test.Errorf("err = %v, want ErrCompareTooLarge", err)
	}
}

// A comparison numbers its lines as the files do, not from 1.
func TestCompareNumbersLinesFromWhereTheyStartInTheirFiles(test *testing.T) {
	comparison, err := Compare(
		Text{Path: "a", FirstLine: 210, Lines: []string{"x", "y", "z"}},
		Text{Path: "b", FirstLine: 35, Lines: []string{"x", "z", "w"}},
		false,
	)
	if err != nil {
		test.Fatal(err)
	}
	type numbers struct{ Old, New int }
	var got []numbers
	for _, line := range comparison.File.Hunks[0].Lines {
		got = append(got, numbers{line.Old, line.New})
	}
	want := []numbers{{210, 35}, {211, 0}, {212, 36}, {0, 37}}
	if difference := cmp.Diff(want, got); difference != "" {
		test.Errorf("numbers (-want +got):\n%s", difference)
	}
	hunk := comparison.File.Hunks[0]
	if hunk.OldStart != 210 || hunk.OldLines != 3 || hunk.NewStart != 35 || hunk.NewLines != 3 {
		test.Errorf("hunk = -%d,%d +%d,%d; want -210,3 +35,3", hunk.OldStart, hunk.OldLines, hunk.NewStart, hunk.NewLines)
	}
}
