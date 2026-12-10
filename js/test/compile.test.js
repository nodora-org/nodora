import { expect, test } from "bun:test";
const { CompileError, createEngine } = require("../lib/index.js");

test("compile", async () => {
  const src = "rule Test{ out x = 1 }";
  const engine = await createEngine();
  const ruleset = engine.compile(src);
  expect(typeof ruleset).toBe("object");
  expect(JSON.stringify(ruleset)).toContain("Test");
});

test("compile with syntax error", async () => {
  const src = "rule Test{ a + 1 }";
  const engine = await createEngine();
  expect(() => engine.compile(src)).toThrow(/syntax error/);
});

async function compileError(src, options) {
  const engine = await createEngine();
  try {
    engine.compile(src, options);
  } catch (error) {
    expect(error).toBeInstanceOf(CompileError);
    expect(error).toBeInstanceOf(Error);
    expect(error.name).toBe("CompileError");
    expect(error.stack).toBeString();
    return error;
  }
  throw new Error("expected an error");
}

test("syntax error", async () => {
  const error = await compileError("rule R {\n  out x = \n}");
  expect(error.message).toBe("3:2: syntax error");
  expect(error.pos).toEqual({ line: 3, col: 1 });
  expect(error.errors).toBeUndefined();
});

test("semantic errors", async () => {
  const error = await compileError("rule R {\n  out x = a\n  out y = f(1)\n}");
  expect(error.message).toBe(
    "2:11: undefined symbol 'a'\n3:11: undefined function 'f'",
  );
  expect(error.pos).toBeUndefined();
  expect(error.errors).toEqual([
    {
      message: "undefined symbol 'a'",
      span: { start: { line: 2, col: 10 }, end: { line: 2, col: 11 } },
    },
    {
      message: "undefined function 'f'",
      span: { start: { line: 3, col: 10 }, end: { line: 3, col: 14 } },
    },
  ]);
});

test("error while folding constants", async () => {
  const error = await compileError('rule R { out x = base64::decode("%%") }');
  expect(error.message).toContain("base64::decode");
  expect(error.pos).toBeUndefined();
  expect(error.errors).toBeUndefined();
});

const schemas = {
  "app.schema": "Address { city: string }\nApplicant { age: number, home: Address }",
};

test("compile with schemas", async () => {
  const engine = await createEngine();
  const src = 'rule R for Applicant { out x = input.home.city == "Springfield" }';
  const ruleset = engine.compile(src, { schemas });

  const evaluator = engine.createEvaluator(ruleset);
  const result = evaluator.evaluate("R", { age: 1, home: { city: "Springfield" } });
  expect(result.outputs).toEqual({ x: true });
  evaluator.destroy();
});

test("input is checked against the schema", async () => {
  const engine = await createEngine();
  const ruleset = engine.compile("rule R for Applicant { out x = input.age }", { schemas });
  const input = { age: "1", home: {} };

  const evaluator = engine.createEvaluator(ruleset);
  expect(() => evaluator.evaluate("R", input)).toThrow(
    "input does not match schema Applicant:\n  input.age: expected number, got string\n  input.home.city: missing required field",
  );
  evaluator.destroy();
});

test("schema types are checked", async () => {
  const error = await compileError("rule R for Applicant { out x = input.home.cty }", { schemas });
  expect(error.errors).toEqual([
    {
      message: "unknown property 'cty' on 'input.home' (Address)",
      span: { start: { line: 1, col: 31 }, end: { line: 1, col: 41 } },
    },
  ]);
});

test("rule with schema but none provided", async () => {
  const error = await compileError("rule R for Applicant { out x = 1 }");
  expect(error.message).toContain("rule 'R' uses schema 'Applicant', but no schema was provided");
});

test("invalid schema", async () => {
  const error = await compileError("rule R { out x = 1 }", {
    schemas: { "bad.schema": "A {\n  x string\n}" },
  });
  expect(error.message).toBe('bad.schema:2:5: expected ":", got "string"');
  expect(error.errors).toEqual([
    { message: 'expected ":", got "string"', schema: "bad.schema", pos: { line: 2, col: 4 } },
  ]);
});

test("multiple schema errors", async () => {
  const error = await compileError("rule R { out x = 1 }", {
    schemas: { "a.schema": "A {\n  x: Foo\n}", "b.schema": "B { y: Bar }" },
  });
  expect(error.message).toBe('a.schema:2:6: unknown type "Foo"\nb.schema:1:8: unknown type "Bar"');
  expect(error.errors).toEqual([
    { message: 'unknown type "Foo"', schema: "a.schema", pos: { line: 2, col: 5 } },
    { message: 'unknown type "Bar"', schema: "b.schema", pos: { line: 1, col: 7 } },
  ]);
});

test("schemas must be an object of strings", async () => {
  const engine = await createEngine();
  expect(() => engine.compile("rule R { out x = 1 }", { schemas: "A { x: string }" })).toThrow(
    "schemas must be an object",
  );
  expect(() => engine.compile("rule R { out x = 1 }", { schemas: { a: 1 } })).toThrow(
    'schema "a" must be a string',
  );
});
