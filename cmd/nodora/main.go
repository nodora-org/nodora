package main

import (
	"context"
	"fmt"
	"os"

	"github.com/urfave/cli/v3"
	version "nodora.org/nodora"
	"nodora.org/nodora/cmd/nodora/actions"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/nir"
	_ "nodora.org/nodora/pkg/registry/all"
)

func main() {
	cmd := &cli.Command{
		Name:  "nodora",
		Usage: "Compile and evaluate rules",
		Commands: []*cli.Command{
			{
				Name:  "version",
				Usage: "Print version",
				Action: func(ctx context.Context, c *cli.Command) error {
					fmt.Println(version.Get())
					return nil
				},
			},
			{
				Name:  "compile",
				Usage: "Compile a ruleset",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "file", Aliases: []string{"f"}, Required: true},
					&cli.StringFlag{Name: "output", Aliases: []string{"o"}},
					&cli.StringSliceFlag{
						Name:  "schema",
						Usage: "Schema file for rules that use them (can be repeated)",
					},
				},
				Action: actions.Compile,
			},
			{
				Name:      "test",
				Usage:     "Run ruleset tests (<name>.ruleset paired with <name>.test.json)",
				ArgsUsage: "[paths...]",
				Flags: []cli.Flag{
					&cli.StringSliceFlag{
						Name:  "schema",
						Usage: "Schema file for rules that use them (can be repeated)",
					},
					&cli.StringFlag{
						Name:  "filter",
						Usage: "Run only cases whose name matches this regular expression",
					},
					&cli.BoolFlag{
						Name:  "strict",
						Usage: "Fail on outputs not listed in expected, and treat missing emitted_signals as none",
					},
					&cli.BoolFlag{
						Name:    "verbose",
						Aliases: []string{"v"},
						Usage:   "List passing cases too",
					},
				},
				Action: actions.Test,
			},
			{
				Name:      "registry",
				Usage:     "List available namespaces and functions",
				ArgsUsage: "[namespace]",
				Action:    actions.Registry,
			},
			{
				Name:    "eval",
				Aliases: []string{"run"},
				Usage:   "Evaluate a rule",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "file", Aliases: []string{"f"}, Required: true},
					&cli.StringFlag{Name: "rule", Aliases: []string{"r"}},
					&cli.StringFlag{Name: "input-file", Aliases: []string{"i"}},
					&cli.BoolFlag{Name: "stdin"},
					&cli.BoolFlag{
						Name:    "quiet",
						Aliases: []string{"q"},
						Usage:   "Print only the JSON result",
					},
					&cli.BoolFlag{
						Name:    "trace",
						Aliases: []string{"debug"},
						Usage:   "Print a step-by-step evaluation report",
					},
					&cli.IntFlag{
						Name:  "trace-lambda-frames",
						Value: nir.DefaultMaxLambdaFrames,
						Usage: "Max lambda invocations shown per call site in a trace",
					},
					&cli.StringFlag{
						Name:  "diagnostic-level",
						Value: "3",
						Usage: "Lowest level of diagnostics to report: 1 (note), 2 (warning) or 3 (error)",
					},
					&cli.IntFlag{
						Name:  "diagnostic-limit",
						Value: diag.DefaultLimit,
						Usage: "Most diagnostics to report, 0 for no limit",
					},
					&cli.StringFlag{
						Name:  "fail-on",
						Usage: "Abort on the first diagnostic at or above this level: 1 (note), 2 (warning) or 3 (error)",
					},
					&cli.StringSliceFlag{
						Name:    "exec",
						Aliases: []string{"e"},
						Usage:   "Execute command on signal emission (format: signal_name=command)",
					},
				},
				Action: actions.Eval,
			},
		},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		fmt.Printf("(>_<) %v\n", err)
		os.Exit(1)
	}
}
