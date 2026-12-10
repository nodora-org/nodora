package semantics

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"nodora.org/nodora/internal/parser"
	_ "nodora.org/nodora/pkg/registry/all"
	"nodora.org/nodora/pkg/schema"
)

func TestSemantics(t *testing.T) {
	files, _ := filepath.Glob("testdata/*.ruleset")

	for _, file := range files {
		testName := strings.TrimSuffix(filepath.Base(file), ".ruleset")
		t.Run(testName, func(t *testing.T) {
			srcBytes, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}

			src := string(srcBytes)
			expected := extractExpectedErrors(src)
			src = stripErrorComments(src)

			program, err := parser.Parse(src)
			if err != nil {
				t.Fatalf("Failed to parse: %v", err)
			}

			analyzer := NewSemanticAnalyzer(src)

			// a sibling <name>.schema provides the schemas rules may use
			schemaPath := strings.TrimSuffix(file, ".ruleset") + ".schema"
			if _, err := os.Stat(schemaPath); err == nil {
				schemas, err := schema.Load(schemaPath)
				if err != nil {
					t.Fatal(err)
				}
				analyzer.Schemas = schemas
			}

			err = analyzer.Analyze(program)

			if err == nil && len(expected) > 0 {
				t.Fatalf("Expected %d error(s) but got none", len(expected))
			}

			if err != nil {
				if semErrs, ok := err.(*SemanticErrors); ok {
					compareErrors(t, expected, semErrs)
				}
			}
		})
	}
}

type ExpectedError struct {
	Line    int
	Message string
}

func extractExpectedErrors(src string) []ExpectedError {
	var expected []ExpectedError

	lines := strings.Split(src, "\n")
	for i, line := range lines {
		_, after, ok := strings.Cut(line, "// ERROR:")
		if !ok {
			continue
		}

		msg := strings.TrimSpace(after)
		expected = append(expected, ExpectedError{
			Line:    i + 1,
			Message: msg,
		})
	}

	return expected
}

func stripErrorComments(src string) string {
	var cleaned []string

	lines := strings.Split(src, "\n")
	for _, line := range lines {
		if idx := strings.Index(line, "// ERROR:"); idx != -1 {
			line = line[:idx]
		}
		cleaned = append(cleaned, line)
	}

	return strings.Join(cleaned, "\n")
}

func compareErrors(t *testing.T, expected []ExpectedError, actual *SemanticErrors) {
	if len(expected) != actual.Count() {
		t.Fatalf("Expected %d error(s), got %d:\n%s",
			len(expected),
			actual.Count(),
			actual.Error(),
		)
	}

	unmatched := slices.Clone(actual.Errors)

	for _, exp := range expected {
		found := false

		for i, err := range unmatched {
			var se *SourceError
			if errors.As(err, &se) && se.Span.Start.Line == exp.Line && strings.Contains(se.Message, exp.Message) {
				unmatched = append(unmatched[:i], unmatched[i+1:]...)
				found = true
				break
			}
		}

		if !found {
			t.Errorf("Expected error on line %d: %q", exp.Line, exp.Message)
		}
	}
}
