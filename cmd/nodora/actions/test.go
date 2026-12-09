package actions

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
	"nodora.org/nodora/pkg/tester"
)

func Test(ctx context.Context, cmd *cli.Command) error {
	opts := tester.Options{Strict: cmd.Bool("strict")}
	if pattern := cmd.String("filter"); pattern != "" {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return fmt.Errorf("invalid --filter pattern: %v", err)
		}
		opts.Filter = re
	}
	verbose := cmd.Bool("verbose")

	// report errors in shared schemas once, not for every suite
	if _, err := loadSchemas(cmd); err != nil {
		return err
	}
	opts.SchemaFiles = cmd.StringSlice("schema")

	suites, err := tester.Discover(cmd.Args().Slice())
	if err != nil {
		return err
	}
	if len(suites) == 0 {
		return fmt.Errorf("no tests found")
	}

	start := time.Now()
	var passed, failed, skipped, brokenSuites int

	for _, s := range suites {
		res := tester.Run(s, opts)
		skipped += res.Skipped

		if res.Error != nil {
			brokenSuites++
			fmt.Printf("FAIL %s\n", s.RulesetPath)
			var ce *tester.CompileError
			if errors.As(res.Error, &ce) {
				fmt.Print(indent(formatCompileError(s.RulesetPath, ce.Err), "     "))
			} else {
				fmt.Printf("     %v\n", res.Error)
			}
			continue
		}

		var suitePassed int
		for i := range res.Cases {
			if res.Cases[i].Passed() {
				suitePassed++
			}
		}
		suiteFailed := len(res.Cases) - suitePassed
		passed += suitePassed
		failed += suiteFailed

		if len(res.Cases) == 0 && !verbose {
			continue
		}

		status := "ok  "
		if suiteFailed > 0 {
			status = "FAIL"
		}
		fmt.Printf("%s %s (%d/%d passed)\n", status, s.RulesetPath, suitePassed, len(res.Cases))

		for i := range res.Cases {
			c := &res.Cases[i]
			if c.Passed() {
				if verbose {
					fmt.Printf("     pass %s\n", caseTitle(c))
				}
				continue
			}
			fmt.Printf("     FAIL %s\n", caseTitle(c))
			for _, f := range c.Failures {
				fmt.Print(indent(f+"\n", "         "))
			}
		}
	}

	fmt.Println("---")
	summary := fmt.Sprintf("%d passed, %d failed", passed, failed)
	if skipped > 0 {
		summary += fmt.Sprintf(", %d skipped", skipped)
	}
	if brokenSuites > 0 {
		summary += fmt.Sprintf(", %d file(s) could not run", brokenSuites)
	}
	fmt.Printf("%s across %d file(s) in %.2f ms\n", summary, len(suites), float64(time.Since(start).Microseconds())/1000)

	if failed > 0 || brokenSuites > 0 {
		return fmt.Errorf("tests failed")
	}
	if passed == 0 {
		fmt.Println("warning: no test cases ran")
	}
	return nil
}

func caseTitle(c *tester.CaseResult) string {
	title := c.Label()
	if c.Name != "" {
		title = fmt.Sprintf("#%d %s", c.Index+1, c.Name)
	}
	return title
}

func indent(s, prefix string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = prefix + l
		}
	}
	return strings.Join(lines, "\n") + "\n"
}
