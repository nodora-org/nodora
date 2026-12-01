package compiler

import (
	"nodora.org/nodora/internal/optimizer"
	"nodora.org/nodora/internal/optimizer/passes"
	"nodora.org/nodora/internal/parser"
	"nodora.org/nodora/internal/semantics"
	"nodora.org/nodora/pkg/nir"
	"nodora.org/nodora/pkg/registry"
)

type Compiler struct {
	// Resolves the functions the source calls, nil being the global registry.
	// It is not part of the compiled ruleset: an evaluator has its own.
	Registry *registry.Registry
}

func NewCompiler() *Compiler {
	return &Compiler{}
}

func (c *Compiler) Compile(src string) (*nir.Ruleset, error) {
	r := c.Registry
	if r == nil {
		r = registry.Global()
	}

	p, err := parser.Parse(src)
	if err != nil {
		return nil, err
	}

	analyzer := semantics.NewSemanticAnalyzer(src)
	analyzer.Registry = r
	if err := analyzer.Analyze(p); err != nil {
		return nil, err
	}

	builder := nir.NewBuilder()
	ruleset, err := builder.Build(p)
	if err != nil {
		return nil, err
	}

	folding := passes.NewConstantFolding()
	folding.Registry = r

	opt := optimizer.NewOptimizer()
	opt.AddPass(passes.NewRepeatedPass(10, folding, passes.NewConstantPropagation()))
	opt.AddPass(passes.NewDeadCodeElimination())
	opt.AddPass(passes.NewSymbolRemap())

	if err := opt.Run(ruleset); err != nil {
		return nil, err
	}

	return ruleset, nil
}
