%{
package parser

import (
	"fmt"
    "nodora.org/nodora/internal/ast"
)

%}

%union {
    str     string
    node    ast.Node
    nodes   []ast.Node
    param   ast.Param
    params  []ast.Param
    stmt    ast.Statement
    stmts   []ast.Statement
    expr    ast.Expr
    exprs   []ast.Expr
    span    ast.Span
    prop    ast.ObjectProperty
    props   []ast.ObjectProperty
    arm     *ast.MatchArm
    arms    []*ast.MatchArm
    pat     *ast.MatchPattern
    pats    []*ast.MatchPattern
}

%token <str> IDENT STRING NUMBER
%token <span> TRUE FALSE NULL SIGNAL RULE CONST EMIT WHEN OUT IN IF THEN ELSE MATCH FOR
%token <span> LPAREN RPAREN LBRACE RBRACE LBRACKET RBRACKET COLON COMMA QMARK DOT NAMESPACE
%token <span> PLUS MINUS STAR SLASH MOD
%token <span> GT LT GTE LTE EQ NEQ AND OR NOT ASSIGN FATARROW
%token <span> PIPE DOTDOT DOTDOTEQ

%type <node> decl signal_decl rule_decl const_decl
%type <nodes> decl_list
%type <param> param
%type <params> param_list params_opt
%type <stmt> stmt assign_stmt emit_stmt
%type <stmts> stmt_list
%type <expr> expr conditional_expr match_expr literal_pattern range_bound
%type <expr> logical_or_expr logical_and_expr equality_expr relational_expr membership_expr additive_expr multiplicative_expr unary_expr postfix_expr primary_expr
%type <exprs> arg_list args_opt
%type <str> field_name
%type <prop> obj_prop
%type <props> obj_prop_list obj_props_opt
%type <arm> match_arm cond_arm
%type <arms> match_arms cond_arms
%type <pat> match_pattern
%type <pats> pattern_alts

%right QMARK
%left OR
%left AND
%left EQ NEQ
%left IN
%left GT LT GTE LTE
%left PLUS MINUS
%left STAR SLASH MOD
%right NOT

%%

program
    : decl_list
        { yylex.(*lexer).result = &ast.Program{Decls: $1} }
    ;

decl_list
    : /* empty */
        { $$ = []ast.Node{} }
    | decl_list decl
        { $$ = append($1, $2) }
    ;

decl
    : signal_decl
        { $$ = $1 }
    | rule_decl
        { $$ = $1 }
    | const_decl
        { $$ = $1 }
    ;

signal_decl
    : SIGNAL IDENT LPAREN params_opt RPAREN
        {
          s := &ast.Signal{Name: $2, Params: $4}
          s.Span = $1.Merge($5)
          $$ = s
        }
    ;

rule_decl
    : RULE IDENT LBRACE stmt_list RBRACE
        {
          r := &ast.Rule{Name: $2, Statements: $4}
          r.Span = $1.Merge($5)
          $$ = r
        }
    | RULE IDENT FOR IDENT LBRACE stmt_list RBRACE
        {
          r := &ast.Rule{Name: $2, Statements: $6, Schema: $4, SchemaSpan: $<span>4}
          r.Span = $1.Merge($7)
          $$ = r
        }
    ;

const_decl
    : CONST IDENT ASSIGN expr
        {
          c := &ast.Const{Name: $2, Value: $4}
          c.Span = $1.Merge($4.GetSpan())
          $$ = c
        }
    ;

param
    : IDENT
        { 
          $$ = ast.Param{Name: $1}
          $$.Span = $<span>1
        }
    ;

param_list
    : param
        { $$ = []ast.Param{$1} }
    | param_list COMMA param
        { $$ = append($1, $3) }
    ;

params_opt
    :
        { $$ = []ast.Param{} }
    | param_list
        { $$ = $1 }
    | param_list COMMA
        { $$ = $1 }
    ;

stmt_list
    : /* empty */
        { $$ = []ast.Statement{} }
    | stmt_list stmt
        { $$ = append($1, $2) }
    ;

stmt
    : assign_stmt
        { $$ = $1 }
    | emit_stmt
        { $$ = $1 }
    ;

assign_stmt
    : IDENT ASSIGN expr
        { 
          a := &ast.Assignment{Name: $1, Expr: $3, IsOut: false}
          a.Span = $<span>1.Merge($3.GetSpan())
          $$ = a
        }
    | OUT IDENT ASSIGN expr
        { 
          a := &ast.Assignment{Name: $2, Expr: $4, IsOut: true}
          a.Span = $1.Merge($4.GetSpan())
          $$ = a
        }
    ;

emit_stmt
    : EMIT IDENT LPAREN args_opt RPAREN WHEN expr
        { 
          e := &ast.EmitStatement{Signal: $2, Args: $4, Condition: $7}
          e.Span = $1.Merge($7.GetSpan())
          $$ = e
        }
    | EMIT IDENT LPAREN args_opt RPAREN
        { 
          e := &ast.EmitStatement{Signal: $2, Args: $4}
          e.Span = $1.Merge($5)
          $$ = e
        }
    ;

expr
    : PIPE param_list PIPE expr
        { 
          le := &ast.LambdaExpr{Params: $2, Body: $4}
          le.Span = $1.Merge($4.GetSpan())
          $$ = le
        }
    | conditional_expr
        { $$ = $1 }
    ;

conditional_expr
    : logical_or_expr
        { $$ = $1 }
    | IF expr THEN expr ELSE conditional_expr
        {
          c := &ast.ConditionalExpr{Cond: $2, Then: $4, Else: $6}
          c.Span = $1.Merge($6.GetSpan())
          $$ = c
        }
    | logical_or_expr QMARK expr COLON conditional_expr
        {
          c := &ast.ConditionalExpr{Cond: $1, Then: $3, Else: $5}
          c.Span = $1.GetSpan().Merge($5.GetSpan())
          $$ = c
        }
    | match_expr
        { $$ = $1 }
    ;

match_expr
    : MATCH logical_or_expr LBRACE match_arms RBRACE
        {
          m := &ast.MatchExpr{Value: $2, Arms: $4}
          m.Span = $1.Merge($5)
          $$ = m
        }
    | MATCH logical_or_expr LBRACE match_arms COMMA RBRACE
        {
          m := &ast.MatchExpr{Value: $2, Arms: $4}
          m.Span = $1.Merge($6)
          $$ = m
        }
    | MATCH LBRACE cond_arms RBRACE
        {
          m := &ast.MatchExpr{Arms: $3}
          m.Span = $1.Merge($4)
          $$ = m
        }
    | MATCH LBRACE cond_arms COMMA RBRACE
        {
          m := &ast.MatchExpr{Arms: $3}
          m.Span = $1.Merge($5)
          $$ = m
        }
    ;

cond_arms
    : cond_arm
        { $$ = []*ast.MatchArm{$1} }
    | cond_arms COMMA cond_arm
        { $$ = append($1, $3) }
    ;

cond_arm
    : expr FATARROW expr
        { $$ = condArm($1, $3) }
    ;

match_arms
    : match_arm
        { $$ = []*ast.MatchArm{$1} }
    | match_arms COMMA match_arm
        { $$ = append($1, $3) }
    ;

match_arm
    : pattern_alts FATARROW expr
        {
          a := &ast.MatchArm{Patterns: $1, Body: $3}
          a.Span = $1[0].Span.Merge($3.GetSpan())
          $$ = a
        }
    | pattern_alts WHEN expr FATARROW expr
        {
          a := &ast.MatchArm{Patterns: $1, Guard: $3, Body: $5}
          a.Span = $1[0].Span.Merge($5.GetSpan())
          $$ = a
        }
    ;

pattern_alts
    : match_pattern
        { $$ = []*ast.MatchPattern{$1} }
    | pattern_alts PIPE match_pattern
        { $$ = append($1, $3) }
    ;

match_pattern
    : IDENT
        {
          p := &ast.MatchPattern{Kind: ast.PatternBinding, Name: $1}
          p.Span = $<span>1
          $$ = p
        }
    | literal_pattern
        {
          p := &ast.MatchPattern{Kind: ast.PatternLiteral, Value: $1}
          p.Span = $1.GetSpan()
          $$ = p
        }
    | IN postfix_expr
        {
          p := &ast.MatchPattern{Kind: ast.PatternIn, Value: $2}
          p.Span = $1.Merge($2.GetSpan())
          $$ = p
        }
    | range_bound DOTDOT range_bound
        { $$ = rangePattern($1, $3, false, $1.GetSpan().Merge($3.GetSpan())) }
    | range_bound DOTDOTEQ range_bound
        { $$ = rangePattern($1, $3, true, $1.GetSpan().Merge($3.GetSpan())) }
    | range_bound DOTDOT
        { $$ = rangePattern($1, nil, false, $1.GetSpan().Merge($2)) }
    | DOTDOT range_bound
        { $$ = rangePattern(nil, $2, false, $1.Merge($2.GetSpan())) }
    | DOTDOTEQ range_bound
        { $$ = rangePattern(nil, $2, true, $1.Merge($2.GetSpan())) }
    ;

range_bound
    : NUMBER
        {
          n := &ast.NumberLiteral{Raw: $1}
          n.Span = $<span>1
          $$ = n
        }
    | MINUS NUMBER
        {
          n := &ast.NumberLiteral{Raw: $2}
          n.Span = $<span>2
          u := &ast.UnaryExpr{Op: "-", Expr: n}
          u.Span = $1.Merge($<span>2)
          $$ = u
        }
    | IDENT
        {
          i := &ast.Identifier{Name: $1}
          i.Span = $<span>1
          $$ = i
        }
    ;

literal_pattern
    : NUMBER
        {
          n := &ast.NumberLiteral{Raw: $1}
          n.Span = $<span>1
          $$ = n
        }
    | MINUS NUMBER
        {
          n := &ast.NumberLiteral{Raw: $2}
          n.Span = $<span>2
          u := &ast.UnaryExpr{Op: "-", Expr: n}
          u.Span = $1.Merge($<span>2)
          $$ = u
        }
    | STRING
        {
          s := &ast.StringLiteral{Value: $1}
          s.Span = $<span>1
          $$ = s
        }
    | TRUE
        {
          b := &ast.BoolLiteral{Value: true}
          b.Span = $1
          $$ = b
        }
    | FALSE
        {
          b := &ast.BoolLiteral{Value: false}
          b.Span = $1
          $$ = b
        }
    | NULL
        {
          n := &ast.NullLiteral{}
          n.Span = $1
          $$ = n
        }
    ;

logical_or_expr
    : logical_or_expr OR logical_and_expr
        { 
          b := &ast.BinaryExpr{Left: $1, Op: "||", Right: $3}
          b.Span = $1.GetSpan().Merge($3.GetSpan())
          $$ = b
        }
    | logical_and_expr
        { $$ = $1 }
    ;

logical_and_expr
    : logical_and_expr AND equality_expr
        { 
          b := &ast.BinaryExpr{Left: $1, Op: "&&", Right: $3}
          b.Span = $1.GetSpan().Merge($3.GetSpan())
          $$ = b
        }
    | equality_expr
        { $$ = $1 }
    ;

equality_expr
    : equality_expr EQ relational_expr
        { 
          b := &ast.BinaryExpr{Left: $1, Op: "==", Right: $3}
          b.Span = $1.GetSpan().Merge($3.GetSpan())
          $$ = b
        }
    | equality_expr NEQ relational_expr
        { 
          b := &ast.BinaryExpr{Left: $1, Op: "!=", Right: $3}
          b.Span = $1.GetSpan().Merge($3.GetSpan())
          $$ = b
        }
    | relational_expr
        { $$ = $1 }
    ;

relational_expr
    : relational_expr GT membership_expr
        { 
          b := &ast.BinaryExpr{Left: $1, Op: ">", Right: $3}
          b.Span = $1.GetSpan().Merge($3.GetSpan())
          $$ = b
        }
    | relational_expr LT membership_expr
        { 
          b := &ast.BinaryExpr{Left: $1, Op: "<", Right: $3}
          b.Span = $1.GetSpan().Merge($3.GetSpan())
          $$ = b
        }
    | relational_expr GTE membership_expr
        { 
          b := &ast.BinaryExpr{Left: $1, Op: ">=", Right: $3}
          b.Span = $1.GetSpan().Merge($3.GetSpan())
          $$ = b
        }
    | relational_expr LTE membership_expr
        { 
          b := &ast.BinaryExpr{Left: $1, Op: "<=", Right: $3}
          b.Span = $1.GetSpan().Merge($3.GetSpan())
          $$ = b
        }
    | membership_expr
        { $$ = $1 }
    ;

membership_expr
    : membership_expr IN postfix_expr
        { 
          b := &ast.BinaryExpr{Left: $1, Op: "in", Right: $3}
          b.Span = $1.GetSpan().Merge($3.GetSpan())
          $$ = b
        }
    | additive_expr
        { $$ = $1 }
    ;

additive_expr
    : additive_expr PLUS multiplicative_expr
        { 
          b := &ast.BinaryExpr{Left: $1, Op: "+", Right: $3}
          b.Span = $1.GetSpan().Merge($3.GetSpan())
          $$ = b
        }
    | additive_expr MINUS multiplicative_expr
        { 
          b := &ast.BinaryExpr{Left: $1, Op: "-", Right: $3}
          b.Span = $1.GetSpan().Merge($3.GetSpan())
          $$ = b
        }
    | multiplicative_expr
        { $$ = $1 }
    ;

multiplicative_expr
    : multiplicative_expr STAR unary_expr
        { 
          b := &ast.BinaryExpr{Left: $1, Op: "*", Right: $3}
          b.Span = $1.GetSpan().Merge($3.GetSpan())
          $$ = b
        }
    | multiplicative_expr SLASH unary_expr
        { 
          b := &ast.BinaryExpr{Left: $1, Op: "/", Right: $3}
          b.Span = $1.GetSpan().Merge($3.GetSpan())
          $$ = b
        }
    | multiplicative_expr MOD unary_expr
        { 
            b := &ast.BinaryExpr{Left: $1, Op: "%", Right: $3}
            b.Span = $1.GetSpan().Merge($3.GetSpan())
            $$ = b
        }
    | unary_expr
        { $$ = $1 }
    ;

unary_expr
    : postfix_expr
        { $$ = $1 }
    | NOT unary_expr
        { 
          u := &ast.UnaryExpr{Op: "!", Expr: $2}
          u.Span = $1.Merge($2.GetSpan())
          $$ = u
        }
    | MINUS unary_expr
        { 
          u := &ast.UnaryExpr{Op: "-", Expr: $2}
          u.Span = $1.Merge($2.GetSpan())
          $$ = u
        }
    ;

postfix_expr
    : primary_expr
        { $$ = $1 }
    | IDENT NAMESPACE IDENT LPAREN args_opt RPAREN
        {
          c := &ast.CallExpr{Namespace: $1, Name: $3, Args: $5}
          c.Span = $<span>1.Merge($6)
          $$ = c
        }
    | IDENT LPAREN args_opt RPAREN
        {
          c := &ast.CallExpr{Name: $1, Args: $3}
          c.Span = $<span>1.Merge($4)
          $$ = c
        }
    | postfix_expr DOT field_name
        { 
          s := &ast.SelectorExpr{Expr: $1, Field: $3}
          s.Span = $1.GetSpan().Merge($<span>3)
          $$ = s
        }
    | postfix_expr LBRACKET expr RBRACKET
        { 
          i := &ast.IndexExpr{Expr: $1, Index: $3}
          i.Span = $1.GetSpan().Merge($4)
          $$ = i
        }
    ;

primary_expr
    : IDENT
        { 
          i := &ast.Identifier{Name: $1}
          i.Span = $<span>1
          $$ = i
        }
    | NUMBER
        { 
          n := &ast.NumberLiteral{Raw: $1}
          n.Span = $<span>1
          $$ = n
        }
    | STRING
        { 
          s := &ast.StringLiteral{Value: $1}
          s.Span = $<span>1
          $$ = s
        }
    | TRUE
        { 
          b := &ast.BoolLiteral{Value: true}
          b.Span = $1
          $$ = b
        }
    | FALSE
        {
          b := &ast.BoolLiteral{Value: false}
          b.Span = $1
          $$ = b
        }
    | NULL
        {
          n := &ast.NullLiteral{}
          n.Span = $1
          $$ = n
        }
    | LBRACKET args_opt RBRACKET
        {
          a := &ast.ArrayLiteral{Elements: $2}
          a.Span = $1.Merge($3)
          $$ = a
        }
    | LBRACE obj_props_opt RBRACE
        { ol := &ast.ObjectLiteral{Properties: $2}
          ol.Span = $1.Merge($3)
          $$ = ol
        }
    | LBRACE obj_prop_list COMMA RBRACE
        { ol := &ast.ObjectLiteral{Properties: $2}
          ol.Span = $1.Merge($4)
          $$ = ol
        }
    | LPAREN expr RPAREN
        { $$ = $2 }
    ;

args_opt
    :
        { $$ = []ast.Expr{} }
    | arg_list
        { $$ = $1 }
    | arg_list COMMA
        { $$ = $1 }
    ;

arg_list
    : expr
        { $$ = []ast.Expr{$1} }
    | arg_list COMMA expr
        { $$ = append($1, $3) }
    ;

obj_prop
    : field_name COLON expr
        { 
          p := ast.ObjectProperty{Key: $1, Value: $3}
          p.Span = $<span>1.Merge($3.GetSpan())
          $$ = p
        }
    | STRING COLON expr
        {
          p := ast.ObjectProperty{Key: $1, Value: $3}
          p.Span = $<span>1.Merge($3.GetSpan())
          $$ = p
        }
    ;

field_name
    : IDENT    { $$ = $1 }
    | SIGNAL   { $$ = "signal" }
    | RULE     { $$ = "rule" }
    | CONST    { $$ = "const" }
    | EMIT     { $$ = "emit" }
    | WHEN     { $$ = "when" }
    | OUT      { $$ = "out" }
    | IN       { $$ = "in" }
    | IF       { $$ = "if" }
    | THEN     { $$ = "then" }
    | ELSE     { $$ = "else" }
    | MATCH    { $$ = "match" }
    | FOR      { $$ = "for" }
    | TRUE     { $$ = "true" }
    | FALSE    { $$ = "false" }
    | NULL     { $$ = "null" }
    ;

obj_props_opt
    :
        { $$ = []ast.ObjectProperty{} }
    | obj_prop_list
        { $$ = $1 }
    ;

obj_prop_list
    : obj_prop
        { $$ = []ast.ObjectProperty{$1} }
    | obj_prop_list COMMA obj_prop
        { $$ = append($1, $3) }
    ;

%%

func rangePattern(lo, hi ast.Expr, inclusive bool, span ast.Span) *ast.MatchPattern {
	p := &ast.MatchPattern{Kind: ast.PatternRange, Lo: lo, Hi: hi, Inclusive: inclusive}
	p.Span = span
	return p
}

// builds `_ when cond => body`, or the catch-all when cond is '_'
func condArm(cond, body ast.Expr) *ast.MatchArm {
	p := &ast.MatchPattern{Kind: ast.PatternBinding, Name: "_"}
	p.Span = cond.GetSpan()
	a := &ast.MatchArm{Patterns: []*ast.MatchPattern{p}, Body: body}
	if id, ok := cond.(*ast.Identifier); !ok || id.Name != "_" {
		a.Guard = cond
	}
	a.Span = cond.GetSpan().Merge(body.GetSpan())
	return a
}

type ParserError struct {
    Pos     *ast.Position `json:"pos"`
	Message string        `json:"message"`
}

func (pe ParserError) Error() string {
	return fmt.Sprintf("%d:%d: %s", pe.Pos.Line, pe.Pos.Col+1, pe.Message)
}

func Parse(input string) (*ast.Program, error) {
    l := newLexer(input)
    p := yyNewParser()

    if p.Parse(l) != 0 {
        return nil, &ParserError{
            Pos: &ast.Position{ Line: l.tokLine, Col: l.tokCol },
			Message: l.lastError,
        }
    }

    return l.result, nil
}