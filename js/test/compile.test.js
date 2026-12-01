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

async function compileError(src) {
  const engine = await createEngine();
  try {
    engine.compile(src);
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
