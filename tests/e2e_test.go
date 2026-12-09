package tests

import (
	"path/filepath"
	"strings"
	"testing"

	_ "nodora.org/nodora/pkg/registry/all"
	"nodora.org/nodora/pkg/tester"
)

func TestE2E(t *testing.T) {
	suites, err := tester.Discover([]string{"./testdata"})
	if err != nil {
		t.Fatalf("failed to discover tests: %v", err)
	}
	if len(suites) == 0 {
		t.Fatal("no tests found in ./testdata")
	}

	for _, s := range suites {
		name := filepath.ToSlash(strings.TrimSuffix(s.RulesetPath, tester.RulesetExt))
		name = strings.TrimPrefix(name, "testdata/")

		t.Run(name, func(t *testing.T) {
			res := tester.Run(s, tester.Options{Strict: true})
			if res.Error != nil {
				t.Fatal(res.Error)
			}
			for _, c := range res.Cases {
				if !c.Passed() {
					t.Errorf("%s:\n%s", c.Label(), strings.Join(c.Failures, "\n"))
				}
			}
		})
	}
}
