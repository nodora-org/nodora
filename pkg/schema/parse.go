package schema

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"nodora.org/nodora/internal/ast"
)

// Where something is in a schema: the file and the span of its token. For
// schemas decoded from JSON, file is the location in the JSON and the span is
// zero.
type loc struct {
	file string
	span ast.Span
}

func (l loc) String() string {
	if l.span.Start.Line == 0 {
		return l.file
	}
	return fmt.Sprintf("%s:%d:%d", l.file, l.span.Start.Line, l.span.Start.Col+1)
}

func (l loc) errorf(format string, args ...any) error {
	return &Error{File: l.file, Span: l.span, Message: fmt.Sprintf(format, args...)}
}

// Error is a problem in a schema file. Its span covers the offending token,
// with lines starting at 1 and columns at 0 like spans in rulesets; it is
// empty at the end of the file and zero for schemas decoded from JSON, where
// File is the location in the JSON. Error() prints the column starting at 1.
type Error struct {
	File    string
	Span    ast.Span
	Message string
}

func (e *Error) Error() string {
	return loc{file: e.File, span: e.Span}.String() + ": " + e.Message
}

func Errors(err error) []*Error {
	var out []*Error
	var collect func(error)
	collect = func(err error) {
		if joined, ok := err.(interface{ Unwrap() []error }); ok {
			for _, e := range joined.Unwrap() {
				collect(e)
			}
			return
		}
		var se *Error
		if errors.As(err, &se) {
			out = append(out, se)
		}
	}
	if err != nil {
		collect(err)
	}
	return out
}

type decl struct {
	loc  loc
	name string
	body *objectNode
}

type typeNode interface{ node() }

type nameNode struct {
	loc  loc
	name string
}

type arrayNode struct{ elem typeNode }

type unionNode struct{ members []typeNode }

type objectNode struct{ fields []fieldNode }

type fieldNode struct {
	loc      loc
	name     string
	optional bool
	typ      typeNode
}

func (*nameNode) node()   {}
func (*arrayNode) node()  {}
func (*unionNode) node()  {}
func (*objectNode) node() {}

type tokenKind int

const (
	tokEOF tokenKind = iota
	tokIdent
	tokString
	tokPunct
)

type token struct {
	kind tokenKind
	text string
	loc  loc
}

func (t token) describe() string {
	switch t.kind {
	case tokEOF:
		return "end of file"
	case tokString:
		return strconv.Quote(t.text)
	default:
		return fmt.Sprintf("%q", t.text)
	}
}

func tokenize(src Source) ([]token, error) {
	var toks []token
	s := src.Content
	line, col := 1, 0
	at := func() ast.Position { return ast.Position{Line: line, Col: col} }
	// the location from start up to the current position
	from := func(start ast.Position) loc {
		return loc{file: src.Name, span: ast.Span{Start: start, End: at()}}
	}

	for i := 0; i < len(s); {
		c := s[i]
		start := at()
		switch {
		case c == '\n':
			i++
			line++
			col = 0
		case c == ' ' || c == '\t' || c == '\r':
			i++
			col++
		case c == '/' && i+1 < len(s) && s[i+1] == '/':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case isIdentStart(c):
			first := i
			for i < len(s) && isIdentPart(s[i]) {
				i++
			}
			col += i - first
			toks = append(toks, token{kind: tokIdent, text: s[first:i], loc: from(start)})
		case c == '"':
			first := i
			i++
			for i < len(s) && s[i] != '"' && s[i] != '\n' {
				if s[i] == '\\' {
					i++
				}
				i++
			}
			if i >= len(s) || s[i] != '"' {
				col += min(i, len(s)) - first
				return nil, from(start).errorf("unterminated string")
			}
			i++
			col += i - first
			text, err := strconv.Unquote(s[first:i])
			if err != nil {
				return nil, from(start).errorf("invalid string: %v", err)
			}
			toks = append(toks, token{kind: tokString, text: text, loc: from(start)})
		case strings.ContainsRune("{}<>|:?,", rune(c)):
			i++
			col++
			toks = append(toks, token{kind: tokPunct, text: string(c), loc: from(start)})
		default:
			col++
			return nil, from(start).errorf("unexpected character %q", c)
		}
	}
	return append(toks, token{kind: tokEOF, loc: from(at())}), nil
}

func isIdentStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isIdentPart(c byte) bool {
	return isIdentStart(c) || c >= '0' && c <= '9'
}

type parser struct {
	toks []token
	i    int
}

func parse(src Source) ([]*decl, error) {
	toks, err := tokenize(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}

	var decls []*decl
	for p.peek().kind != tokEOF {
		name, err := p.expectIdent("type name")
		if err != nil {
			return nil, err
		}
		body, err := p.object()
		if err != nil {
			return nil, err
		}
		decls = append(decls, &decl{loc: name.loc, name: name.text, body: body})
	}
	return decls, nil
}

func (p *parser) peek() token { return p.toks[p.i] }

func (p *parser) next() token {
	t := p.toks[p.i]
	if t.kind != tokEOF {
		p.i++
	}
	return t
}

func (p *parser) isPunct(text string) bool {
	t := p.peek()
	return t.kind == tokPunct && t.text == text
}

func (p *parser) expectPunct(text string) error {
	if t := p.next(); t.kind != tokPunct || t.text != text {
		return t.loc.errorf("expected %q, got %s", text, t.describe())
	}
	return nil
}

func (p *parser) expectIdent(what string) (token, error) {
	t := p.next()
	if t.kind != tokIdent {
		return t, t.loc.errorf("expected %s, got %s", what, t.describe())
	}
	return t, nil
}

// object = "{" { field [","] } "}"
func (p *parser) object() (*objectNode, error) {
	if err := p.expectPunct("{"); err != nil {
		return nil, err
	}
	obj := &objectNode{}
	for !p.isPunct("}") {
		f, err := p.field()
		if err != nil {
			return nil, err
		}
		obj.fields = append(obj.fields, f)
		if p.isPunct(",") {
			p.next()
		}
	}
	p.next()
	return obj, nil
}

// field = (ident | string) ["?"] ":" type
func (p *parser) field() (fieldNode, error) {
	t := p.next()
	if t.kind != tokIdent && t.kind != tokString {
		return fieldNode{}, t.loc.errorf("expected field name, got %s", t.describe())
	}
	f := fieldNode{loc: t.loc, name: t.text}
	if p.isPunct("?") {
		p.next()
		f.optional = true
	}
	if err := p.expectPunct(":"); err != nil {
		return fieldNode{}, err
	}
	typ, err := p.typ()
	if err != nil {
		return fieldNode{}, err
	}
	f.typ = typ
	return f, nil
}

// type = term { "|" term }
func (p *parser) typ() (typeNode, error) {
	first, err := p.term()
	if err != nil {
		return nil, err
	}
	if !p.isPunct("|") {
		return first, nil
	}
	members := []typeNode{first}
	for p.isPunct("|") {
		p.next()
		t, err := p.term()
		if err != nil {
			return nil, err
		}
		members = append(members, t)
	}
	return &unionNode{members: members}, nil
}

// term = object | "array" ["<" type ">"] | ident
func (p *parser) term() (typeNode, error) {
	if p.isPunct("{") {
		return p.object()
	}
	name, err := p.expectIdent("type")
	if err != nil {
		return nil, err
	}
	if name.text == "array" {
		if !p.isPunct("<") {
			return &arrayNode{elem: &nameNode{loc: name.loc, name: "any"}}, nil
		}
		p.next()
		elem, err := p.typ()
		if err != nil {
			return nil, err
		}
		if err := p.expectPunct(">"); err != nil {
			return nil, err
		}
		return &arrayNode{elem: elem}, nil
	}
	return &nameNode{loc: name.loc, name: name.text}, nil
}
