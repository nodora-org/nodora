package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/urfave/cli/v3"
	"nodora.org/nodora/pkg/core"
	"nodora.org/nodora/pkg/diag"
	"nodora.org/nodora/pkg/evaluator"
	"nodora.org/nodora/pkg/nir"
)

func formatDuration(d time.Duration) string {
	if d < time.Microsecond {
		return fmt.Sprintf("%d ns", d.Nanoseconds())
	}
	if d < time.Millisecond {
		return fmt.Sprintf("%.2f µs", float64(d.Nanoseconds())/1000)
	}
	if d < time.Second {
		return fmt.Sprintf("%.2f ms", float64(d.Nanoseconds())/1e6)
	}
	return fmt.Sprintf("%.2f s", d.Seconds())
}

func Eval(ctx context.Context, cmd *cli.Command) error {
	filePath := cmd.String("file")

	var raw []byte
	if filePath != "" {
		data, err := os.ReadFile(filePath)
		if err != nil {
			return fmt.Errorf("error reading file: %v", err)
		}
		raw = data
	}

	var ruleset nir.Ruleset
	err := json.Unmarshal([]byte(raw), &ruleset)
	if err != nil {
		return err
	}

	var input core.ValueMap

	inputFile := cmd.String("input-file")
	if inputFile != "" {
		var inputData []byte
		inputData, err = os.ReadFile(inputFile)
		if err != nil {
			return fmt.Errorf("error reading input file: %v", err)
		}
		if err := json.Unmarshal(inputData, &input); err != nil {
			return err
		}
	}

	if inputFile == "" && cmd.Bool("stdin") {
		var inputData []byte
		stat, _ := os.Stdin.Stat()
		if (stat.Mode() & os.ModeCharDevice) != 0 {
			return fmt.Errorf("missing input data, pipe JSON via stdin")
		}
		inputData, err := io.ReadAll(os.Stdin)
		if err != nil {
			return fmt.Errorf("failed to read stdin: %w", err)
		}
		if err := json.Unmarshal(inputData, &input); err != nil {
			return err
		}
	}

	var wg sync.WaitGroup
	evaluator := evaluator.NewEvaluator(&ruleset)
	evaluator.Trace = cmd.Bool("trace")
	policy, err := diagnosticPolicy(cmd.String("diagnostic-level"), cmd.String("fail-on"), int(cmd.Int("diagnostic-limit")))
	if err != nil {
		return err
	}
	evaluator.Diagnostics = policy
	traceOpts := nir.ReportOptions{
		MaxLambdaFrames: cmd.Int("trace-lambda-frames"),
	}

	execFlags := cmd.StringSlice("exec")
	if len(execFlags) > 0 {
		evaluator.SetWaitGroup(&wg)
	}

	for _, execFlag := range execFlags {
		parts := strings.SplitN(execFlag, "=", 2)
		if len(parts) != 2 {
			return fmt.Errorf("invalid exec format: %s (expected signal_name=command)", execFlag)
		}
		signalName := parts[0]
		command := parts[1]

		evaluator.OnSignal(signalName, func(args []any) error {
			cmdStr := command
			for i, arg := range args {
				placeholder := fmt.Sprintf("{%d}", i+1)
				cmdStr = strings.ReplaceAll(cmdStr, placeholder, fmt.Sprintf("%v", arg))
			}

			var shellCmd *exec.Cmd
			if runtime.GOOS == "windows" {
				shellCmd = exec.Command("cmd", "/c", cmdStr)
			} else {
				shellCmd = exec.Command("/bin/sh", "-c", cmdStr)
			}

			shellCmd.Stdout = os.Stdout
			shellCmd.Stderr = os.Stderr
			return shellCmd.Run()
		})
	}

	ruleName := cmd.String("rule")
	if ruleName == "" {
		rules := evaluator.GetRuleNames()
		if len(rules) == 0 {
			return fmt.Errorf("%s contains no rules", filePath)
		}
		if len(rules) > 1 {
			return fmt.Errorf("multiple rules found in %s: please specify which one to run using -r <rule_name>", filePath)
		}
		ruleName = rules[0]
	}

	start := time.Now()
	result, err := evaluator.EvaluateRule(ruleName, input)
	elapsed := time.Since(start)

	if evaluator.Trace {
		if result != nil && result.Trace != nil {
			fmt.Println(result.Trace.Format(traceOpts))
		}
		if err != nil {
			return err
		}
		printDiagnostics(result)
		wg.Wait()
		return nil
	}

	if err != nil {
		return err
	}

	if !cmd.Bool("quiet") {
		printDiagnostics(result)
	}

	encoded, err := marshalJSON(result)
	if err != nil {
		return fmt.Errorf("JSON encoding error: %v", err)
	}
	if !cmd.Bool("quiet") {
		fmt.Printf("\\(^_^)/ evaluation completed in %s\n---\n", formatDuration(elapsed))
	}
	fmt.Println(string(encoded))

	wg.Wait()
	return nil
}

func parseLevelFlag(s string) (diag.Level, error) {
	if n, err := strconv.Atoi(s); err == nil {
		if l := diag.Level(n); n >= int(diag.LevelNote) && n <= int(diag.LevelError) {
			return l, nil
		}
		return 0, fmt.Errorf("unknown diagnostic level %d (expected 1 for note, 2 for warning or 3 for error)", n)
	}
	return diag.ParseLevel(s)
}

func diagnosticPolicy(minLevel, failOn string, limit int) (diag.Policy, error) {
	var p diag.Policy
	var err error
	switch {
	case limit < 0:
		return p, fmt.Errorf("--diagnostic-limit must not be negative, got %d", limit)
	case limit == 0:
		p.Limit = -1
	default:
		p.Limit = limit
	}
	if minLevel != "" {
		if p.MinLevel, err = parseLevelFlag(minLevel); err != nil {
			return p, fmt.Errorf("--diagnostic-level: %w", err)
		}
	}
	if failOn != "" {
		if p.FailOn, err = parseLevelFlag(failOn); err != nil {
			return p, fmt.Errorf("--fail-on: %w", err)
		}
	}
	return p, nil
}

func printDiagnostics(result *evaluator.EvaluationResult) {
	for _, d := range result.Diagnostics {
		fmt.Fprintf(os.Stderr, "(o_o) %s\n", d)
	}
	if result.DroppedDiagnostics > 0 {
		fmt.Fprintf(os.Stderr, "(o_o) %d dropped diagnostic(s)\n", result.DroppedDiagnostics)
	}
}
