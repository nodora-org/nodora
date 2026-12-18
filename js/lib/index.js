import "./wasm_exec.js";
import { loadWasmBinary } from "#wasm-loader";

let wasmInstance = null;
let initPromise = null;

async function init() {
  if (initPromise) return initPromise;
  initPromise = (async () => {
    let GoClass = globalThis.Go;
    if (!GoClass) {
      throw new Error("wasm_exec.js did not define Go class");
    }
    const go = new GoClass();
    const wasmBytes = await loadWasmBinary();

    const result = await WebAssembly.instantiate(wasmBytes, go.importObject);
    wasmInstance = result.instance;
    go.run(wasmInstance);

    return wasmInstance;
  })();

  try {
    return await initPromise;
  } catch (error) {
    initPromise = null;
    wasmInstance = null;
    throw new Error(`init() failed: ${error.message}`);
  }
}

class Evaluator {
  constructor(evaluatorId) {
    this.evaluatorId = evaluatorId;
  }

  getId() {
    return this.evaluatorId;
  }

  evaluate(ruleName, input = {}) {
    const result = globalThis.__nodoraEvaluate(
      this.evaluatorId,
      ruleName,
      input,
    );
    if (result.error) {
      if (typeof result.error === "string") throw new Error(result.error);
      if (result.error.diagnostic) throw new EvaluationError(result.error);
      throw new ValidationError(result.error);
    }
    return result;
  }

  async evaluateAsync(ruleName, input = {}) {
    return this.evaluate(ruleName, input);
  }

  on(signalName, callback) {
    if (typeof callback !== "function") {
      throw new Error("callback must be a function");
    }

    globalThis.__nodoraOnSignal(this.evaluatorId, signalName, callback);
    return this;
  }

  destroy() {
    globalThis.__nodoraDestroy(this.evaluatorId);
  }
}

function assertType(x, type, err) {
  if (!x || typeof x !== type) {
    throw new Error(err);
  }
}

class CompileError extends Error {
  constructor({ message, pos, errors }) {
    super(message);
    this.name = "CompileError";
    if (pos) this.pos = pos;
    if (errors) this.errors = errors;
  }
}

class ValidationError extends Error {
  constructor({ message, rule, schema, fields }) {
    super(message);
    this.name = "ValidationError";
    this.rule = rule;
    this.schema = schema;
    this.fields = fields;
  }
}

const LEVELS = ["note", "warning", "error"];

class DiagnosticError extends Error {
  constructor(level, message) {
    if (!LEVELS.includes(level)) {
      throw new TypeError(
        `unknown diagnostic level "${level}" (expected note, warning or error)`,
      );
    }
    super(message);
    this.name = "DiagnosticError";
    this.level = level;
  }
}

class HaltError extends Error {
  constructor(message) {
    super(message);
    this.name = "HaltError";
  }
}

function reply(fn, args) {
  let data;
  try {
    data = fn(...args);
  } catch (error) {
    if (error instanceof HaltError) return { halt: error.message };
    if (error instanceof DiagnosticError) {
      return { error: error.message, level: error.level };
    }
    return { error: error instanceof Error ? error.message : String(error) };
  }
  if (typeof data?.then === "function") {
    return { halt: "async functions are not supported" };
  }
  return { data };
}

class EvaluationError extends Error {
  constructor({ message, diagnostic }) {
    super(message);
    this.name = "EvaluationError";
    this.diagnostic = diagnostic;
  }
}

class Engine {
  constructor(engineId) {
    this.engineId = engineId;
  }

  registerFunction({ name, namespace, args, returnType, fn }) {
    assertType(name, "string", "name is required and must be a string");
    assertType(
      returnType,
      "string",
      "returnType is required and must be a string",
    );
    assertType(fn, "function", "fn is required and must be a function");

    args = (args || []).map((arg, i) => {
      assertType(arg, "object", `args[${i}] must be an object`);
      assertType(
        arg.name,
        "string",
        `args[${i}].name is required and must be a string`,
      );
      assertType(
        arg.type,
        "string",
        `args[${i}].type is required and must be a string`,
      );

      return {
        name: arg.name,
        type: arg.type,
        required: !!(arg.required ?? true),
      };
    });

    namespace = typeof namespace === "string" ? namespace : "";
    const spec = { name, namespace, args, returnType };

    const result = globalThis.__nodoraRegisterFunction(
      this.engineId,
      spec,
      (...values) => reply(fn, values),
    );
    if (result && result.error) throw new Error(result.error);
    return this;
  }

  compile(src, { schemas } = {}) {
    if (schemas !== undefined) {
      assertType(schemas, "object", "schemas must be an object");
    }
    const result = globalThis.__nodoraCompile(this.engineId, src, schemas);
    if (result.error) {
      throw typeof result.error === "string"
        ? new Error(result.error)
        : new CompileError(result.error);
    }
    return result;
  }

  createEvaluator(ruleset, options = {}) {
    const rulesetJSON =
      typeof ruleset === "string" ? ruleset : JSON.stringify(ruleset);

    const result = globalThis.__nodoraCreateEvaluator(
      this.engineId,
      rulesetJSON,
      options,
    );
    if (result.error) throw new Error(result.error);

    return new Evaluator(result);
  }

  destroy() {
    globalThis.__nodoraDestroyEngine(this.engineId);
  }
}

async function createEngine() {
  if (!wasmInstance) await init();
  return new Engine(globalThis.__nodoraCreateEngine());
}

export {
  CompileError,
  DiagnosticError,
  EvaluationError,
  HaltError,
  ValidationError,
  createEngine,
  Evaluator,
};
