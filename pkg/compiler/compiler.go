package compiler

import (
	"maps"
	"slices"

	"nodora.org/nodora/internal/optimizer"
	"nodora.org/nodora/internal/optimizer/passes"
	"nodora.org/nodora/internal/parser"
	"nodora.org/nodora/internal/semantics"
	"nodora.org/nodora/pkg/nir"
	"nodora.org/nodora/pkg/registry"
	"nodora.org/nodora/pkg/schema"
)

type Compiler struct {
	// Resolves the functions the source calls, nil being the global registry.
	// It is not part of the compiled ruleset: an evaluator has its own.
	Registry *registry.Registry
	// Resolves the schemas rules may name. Nil means none were
	// provided, so rules that name a schema fail to compile.
	Schemas *schema.Set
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
	analyzer.Schemas = c.Schemas
	if err := analyzer.Analyze(p); err != nil {
		return nil, err
	}

	builder := nir.NewBuilder()
	ruleset, err := builder.Build(p)
	if err != nil {
		return nil, err
	}
	if ruleset.Schemas, err = c.inputSchemas(ruleset); err != nil {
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

func (c *Compiler) inputSchemas(ruleset *nir.Ruleset) (*schema.Set, error) {
	var names []string
	for _, name := range slices.Sorted(maps.Keys(ruleset.Rules)) {
		if s := ruleset.Rules[name].Schema; s != "" {
			names = append(names, s)
		}
	}
	if len(names) == 0 {
		return nil, nil
	}
	return c.Schemas.Subset(names...)
}
