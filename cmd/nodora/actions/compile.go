package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v3"
	"nodora.org/nodora/pkg/compiler"
)

func Compile(ctx context.Context, cmd *cli.Command) error {
	filePath := cmd.String("file")

	var input []byte
	if filePath != "" {
		data, err := os.ReadFile(filePath)
		if err != nil {
			return fmt.Errorf("error reading file: %v", err)
		}
		input = data
	}

	schemas, err := loadSchemas(cmd)
	if err != nil {
		return err
	}

	c := compiler.NewCompiler()
	c.Schemas = schemas
	ruleset, err := c.Compile(string(input))

	if err != nil {
		return fmt.Errorf("%v", formatCompileError(filePath, err))
	}

	rulesetEncoded, err := json.Marshal(ruleset)
	if err != nil {
		return fmt.Errorf("json encoding failed: %v", err)
	}

	outputPath := cmd.String("output")
	if outputPath == "" {
		outputPath = strings.TrimSuffix(filePath, filepath.Ext(filePath)) + ".json"
	}

	if err := os.WriteFile(outputPath, rulesetEncoded, 0644); err != nil {
		return fmt.Errorf("failed to write output file: %v", err)
	}

	fmt.Printf("\\(^_^)/ successfully compiled %s to %s\n", filePath, outputPath)
	return nil
}
