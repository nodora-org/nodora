import { expect, test } from "bun:test";

const {
  createEngine,
  DiagnosticError,
  EvaluationError,
  HaltError,
} = require("../lib/index.js");

const number = (name) => ({ name, type: "number" });

// an engine with a single function, js::f
async function engineWith(fn, args = []) {
  const engine = await createEngine();
  return engine.registerFunction({
    namespace: "js",
    name: "f",
    args,
    returnType: "any",
    fn,
  });
}

function run(engine, src, input) {
  const evaluator = engine.createEvaluator(engine.compile(src));
  try {
    return evaluator.evaluate("R", input).outputs;
  } finally {
    evaluator.destroy();
  }
}

function thrownBy(fn) {
  try {
    fn();
  } catch (error) {
    return error;
  }
}

test("register function", async () => {
  const engine = await engineWith((a, b) => a + b, [number("a"), number("b")]);
  const src = "rule R { out result = js::f(input.x, input.y) }";
  expect(run(engine, src, { x: 1, y: 2 })).toEqual({ result: 3 });
});

test("reject async function", async () => {
  const engine = await engineWith(async () => 1);
  expect(() => run(engine, "rule R { out x = js::f() }")).toThrow(
    /async functions are not supported/,
  );
});

test("function that throws", async () => {
  const engine = await engineWith(() => {
    throw new Error("boom");
  });
  const ruleset = engine.compile("rule R { out x = js::f() out y = input.y }");

  // reported as a diagnostic, and the other outputs are kept
  const result = engine.createEvaluator(ruleset).evaluate("R", { y: 1 });
  expect(result.outputs).toEqual({ y: 1 });
  expect(result.diagnostics).toEqual([
    {
      level: "error",
      message: expect.stringContaining("boom"),
      origin: "js::f",
    },
  ]);

  // or aborts evaluation, if the evaluator says so
  const strict = engine.createEvaluator(ruleset, { diagnostics: { failOn: "error" } });
  const error = thrownBy(() => strict.evaluate("R", { y: 1 }));
  expect(error).toBeInstanceOf(EvaluationError);
  expect(error.message).toMatch(/js::f: .*boom/);
  expect(error.diagnostic).toMatchObject({ level: "error", origin: "js::f" });
});

test("function that throws with a level", async () => {
  const thrown = { current: null };
  const engine = await engineWith(() => {
    throw thrown.current;
  });
  const ruleset = engine.compile("rule R { out x = js::f() out y = input.y }");
  const evaluator = engine.createEvaluator(ruleset, { diagnostics: { minLevel: "note" } });
  const evaluate = (error) => {
    thrown.current = error;
    return evaluator.evaluate("R", { y: 1 });
  };

  for (const level of ["note", "warning", "error"]) {
    expect(evaluate(new DiagnosticError(level, "odd"))).toEqual({
      outputs: { y: 1 },
      emitted_signals: [],
      diagnostics: [{ level, message: "odd", origin: "js::f" }],
    });
  }

  // a halt stops evaluation whatever the evaluator's options
  const error = thrownBy(() => evaluate(new HaltError("stop")));
  expect(error).toBeInstanceOf(Error);
  expect(error).not.toBeInstanceOf(EvaluationError);
  expect(error.message).toBe("execution error at op[0]: js::f: stop");

  expect(() => new DiagnosticError("loud", "x")).toThrow(/unknown diagnostic level/);
});

test("diagnostic options", async () => {
  const engine = await createEngine();
  const ruleset = engine.compile("rule R { out x = input.x * 2 }");

  expect(engine.createEvaluator(ruleset).evaluate("R", { x: "a" })).toEqual({
    outputs: {},
    emitted_signals: [],
  });
  const notes = engine.createEvaluator(ruleset, { diagnostics: { minLevel: "note" } });
  expect(notes.evaluate("R", { x: "a" }).diagnostics).toEqual([
    {
      level: "note",
      message: "operator '*' cannot be applied to string \"a\" and number 2",
      origin: "mul",
    },
  ]);
  expect(() =>
    engine.createEvaluator(ruleset, { diagnostics: { minLevel: "loud" } }),
  ).toThrow(/unknown diagnostic level "loud"/);

  const many = engine.compile(
    "rule R { out xs = arrays::map(input.xs, |x| fallback(x.a, 0)) }",
  );
  const xs = Array(150).fill(null);
  const count = (diagnostics) => {
    const r = engine.createEvaluator(many, { diagnostics }).evaluate("R", { xs });
    return [r.diagnostics.length, r.dropped_diagnostics ?? 0];
  };
  expect(count({ minLevel: "note" })).toEqual([100, 50]);
  expect(count({ minLevel: "note", limit: 10 })).toEqual([10, 140]);
  expect(count({ minLevel: "note", limit: -1 })).toEqual([150, 0]);
});

test("function that evaluates", async () => {
  const plain = await createEngine();
  const inner = plain.createEvaluator(
    plain.compile("rule R { out x = input.x * 2 }"),
  );
  const engine = await engineWith(
    (x) => inner.evaluate("R", { x }).outputs.x,
    [number("x")],
  );
  const src = "rule R { out x = js::f(input.x) + 1 }";
  expect(run(engine, src, { x: 20 })).toEqual({ x: 41 });
});

test("functions are not run while compiling", async () => {
  let calls = 0;
  const engine = await engineWith(() => ++calls);
  engine.compile("rule R { out x = js::f() }");
  expect(calls).toBe(0);
});

test("functions are scoped to their engine", async () => {
  const src = "rule R { out x = js::f() }";
  const a = await engineWith(() => "a");
  const b = await engineWith(() => "b"); // same name, no conflict
  expect(run(a, src)).toEqual({ x: "a" });
  expect(run(b, src)).toEqual({ x: "b" });
  expect(run(a, src)).toEqual({ x: "a" });

  // not visible in an engine without it
  const other = await createEngine();
  const undefinedFunction = {
    errors: [
      expect.objectContaining({ message: "undefined function 'js::f'" }),
    ],
  };
  expect(thrownBy(() => other.compile(src))).toMatchObject(undefinedFunction);
  const evaluator = other.createEvaluator(a.compile(src));
  expect(() => evaluator.evaluate("R")).toThrow(/undefined function 'js::f'/);
});

test("a ruleset can be evaluated with another engine", async () => {
  const real = await engineWith(() => "real");
  const mock = await engineWith(() => "mock");
  const ruleset = real.compile("rule R { out x = js::f() }");

  const a = real.createEvaluator(ruleset);
  const b = mock.createEvaluator(JSON.stringify(ruleset));
  expect(a.evaluate("R").outputs.x).toBe("real");
  expect(b.evaluate("R").outputs.x).toBe("mock");
  expect(a.evaluate("R").outputs.x).toBe("real");
});

test("built-in functions", async () => {
  const engine = await createEngine();
  expect(run(engine, "rule R { out x = math::abs(input.x) }", { x: -1 })).toEqual({ x: 1 });
  const override = {
    namespace: "math",
    name: "abs",
    returnType: "number",
    fn: () => 0,
  };
  expect(() => engine.registerFunction(override)).toThrow(/already registered/);
});

test("invalid functions", async () => {
  const engine = await engineWith(() => 1);
  const spec = { namespace: "js", name: "g", returnType: "any", fn: () => 1 };
  const register = (changes) => () =>
    engine.registerFunction({ ...spec, ...changes });

  expect(register({ name: undefined })).toThrow(/name is required/);
  expect(register({ fn: "nope" })).toThrow(/fn is required/);
  expect(register({ returnType: "nope" })).toThrow(/invalid returnType/);
  expect(register({ args: [{ name: "a", type: "nope" }] })).toThrow(
    /invalid args\[0\].type/,
  );
  expect(register({ name: "f" })).toThrow(/already registered/);
  expect(register({ returnType: "array<string|number>" })).not.toThrow();
});

test("destroyed engine", async () => {
  const engine = await engineWith(() => 1);
  const src = "rule R { out x = js::f() }";
  const ruleset = engine.compile(src);
  const evaluator = engine.createEvaluator(ruleset);
  engine.destroy();

  // evaluators outlive it
  expect(evaluator.evaluate("R").outputs.x).toBe(1);

  expect(() => engine.compile(src)).toThrow(Error);
  expect(() => engine.compile(src)).toThrow(/engine not found/);
  expect(() => engine.createEvaluator(ruleset)).toThrow(/engine not found/);
  expect(() =>
    engine.registerFunction({ name: "g", returnType: "any", fn: () => 1 }),
  ).toThrow(/engine not found/);
});

test("exports", () => {
  const exported = Object.keys(require("../lib/index.js")).sort();
  expect(exported).toEqual([
    "CompileError",
    "DiagnosticError",
    "EvaluationError",
    "Evaluator",
    "HaltError",
    "ValidationError",
    "createEngine",
  ]);
});
