package actions

import (
	"fmt"
	"strings"

	"nodora.org/nodora/internal/parser"
	"nodora.org/nodora/internal/semantics"
)

func formatCompileError(filePath string, err error) string {
	switch ce := err.(type) {
	case *semantics.SemanticErrors:
		var sb strings.Builder
		fmt.Fprintf(&sb, "found %v issue(s) in %v\n\n", ce.Count(), filePath)
		for _, e := range ce.Errors {
			fmt.Fprintf(&sb, "> %v:%v\n", filePath, e)
		}
		return sb.String()
	case *parser.ParserError:
		return fmt.Sprintf("%v:%v", filePath, ce)
	default:
		return fmt.Sprintf("%v: %v", filePath, ce)
	}
}
