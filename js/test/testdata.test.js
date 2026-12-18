import { expect, test, describe } from "bun:test";
import { readdirSync, readFileSync, existsSync } from "fs";
import { join, dirname, basename } from "path";
import { fileURLToPath } from "url";

const { createEngine } = require("../lib/index.js");

const __dirname = dirname(fileURLToPath(import.meta.url));
const testRoot = join(__dirname, "../../tests/testdata");

function* walkDir(dir) {
  const entries = readdirSync(dir, { withFileTypes: true });
  for (const entry of entries) {
    const fullPath = join(dir, entry.name);
    if (entry.isDirectory()) {
      yield* walkDir(fullPath);
    } else {
      yield fullPath;
    }
  }
}

function getTestFiles() {
  const tests = [];
  for (const filePath of walkDir(testRoot)) {
    if (filePath.endsWith(".ruleset")) {
      const fileName = basename(filePath, ".ruleset");
      const testDir = dirname(filePath);
      const testPath = join(testDir, `${fileName}.test.json`);

      if (!existsSync(testPath)) {
        console.log(`Skipping ${filePath}: no test file found at ${testPath}`);
        continue;
      }

      tests.push({
        testName: `${basename(testDir)}/${fileName}`,
        rulePath: filePath,
        testPath,
      });
    }
  }
  return tests;
}

// mirrors pkg/tester in strict mode, which tests/e2e_test.go uses, so both
// runners agree on every fixture
const CASE_KEYS = ["name", "rule", "input", "expected", "err", "strict"];
const EXPECTED_KEYS = ["outputs", "emitted_signals", "diagnostics", "dropped_diagnostics"];
const FLOAT_EPSILON = 1e-9;

function checkKeys(obj, allowed, where) {
  for (const key of Object.keys(obj ?? {})) {
    if (!allowed.includes(key)) {
      throw new Error(`${where}: unknown field "${key}"`);
    }
  }
}

function deepEqual(a, b) {
  if (typeof a === "number" && typeof b === "number") {
    if (a === b) return true;
    const scale = Math.max(1, Math.abs(a), Math.abs(b));
    return Math.abs(a - b) <= FLOAT_EPSILON * scale;
  }
  if (Array.isArray(a)) {
    return (
      Array.isArray(b) &&
      a.length === b.length &&
      a.every((x, i) => deepEqual(x, b[i]))
    );
  }
  if (a !== null && b !== null && typeof a === "object" && typeof b === "object") {
    if (Array.isArray(b)) return false;
    const ka = Object.keys(a);
    const kb = Object.keys(b);
    return ka.length === kb.length && ka.every((k) => k in b && deepEqual(a[k], b[k]));
  }
  return a === b;
}

// the message an aborted evaluation would have, as pkg/diag Error formats it
function diagnosticError(d) {
  return d.origin ? `${d.origin}: ${d.message}` : d.message;
}

function matchesDiagnostic(want, d) {
  return (
    (want.level === undefined || want.level === d.level) &&
    d.message.includes(want.message ?? "") &&
    (want.origin === undefined || want.origin === d.origin)
  );
}

function expectEqual(actual, expected) {
  if (!deepEqual(actual, expected)) {
    expect(actual).toEqual(expected); // fails with a readable diff
  }
}

const testFiles = getTestFiles();
const engine = await createEngine();

for (const { testName, rulePath, testPath } of testFiles) {
  describe(testName, async () => {
    const ruleContent = readFileSync(rulePath, "utf8");
    const testSamples = JSON.parse(readFileSync(testPath, "utf8"));

    const schemaPath = rulePath.replace(/\.ruleset$/, ".schema");
    const schemas = existsSync(schemaPath)
      ? { [basename(schemaPath)]: readFileSync(schemaPath, "utf8") }
      : undefined;

    const ruleset = engine.compile(ruleContent, { schemas });
    const ruleNames = Object.keys(ruleset.rules || {}).sort();

    test.each(testSamples.map((tc, i) => [tc.name ?? `case #${i + 1}`, tc]))(
      "%s",
      async (label, tc) => {
        checkKeys(tc, CASE_KEYS, label);
        checkKeys(tc.expected, EXPECTED_KEYS, `${label}: expected`);

        let ruleName = tc.rule;
        if (ruleName !== undefined) {
          expect(ruleNames).toContain(ruleName);
        } else {
          expect(ruleNames).toHaveLength(1);
          ruleName = ruleNames[0];
        }

        if (tc.err !== undefined && typeof tc.err !== "boolean" && typeof tc.err !== "string") {
          throw new Error(`${label}: "err" must be a boolean or a string`);
        }

        const evaluator = engine.createEvaluator(ruleset, {
          // every diagnostic, so that any of them can be expected
          diagnostics: { minLevel: "note", limit: -1 },
        });
        try {
          const run = evaluator.evaluateAsync(ruleName, tc.input ?? {});
          const wantErr = tc.err === true || typeof tc.err === "string";

          let result;
          try {
            result = await run;
          } catch (error) {
            // an evaluation that aborts has no outputs to check
            if (!wantErr) throw error;
            if (typeof tc.err === "string") expect(error.message).toContain(tc.err);
            return;
          }

          // "err" also matches an error diagnostic, as pkg/tester does
          const diagnostics = result.diagnostics ?? [];
          const consumed = diagnostics.map(() => false);
          if (wantErr) {
            const substr = typeof tc.err === "string" ? tc.err : "";
            const i = diagnostics.findIndex(
              (d) => d.level === "error" && diagnosticError(d).includes(substr),
            );
            if (i < 0) {
              throw new Error(`${label}: expected an evaluation error containing "${substr}", got ${JSON.stringify(diagnostics)}`);
            }
            consumed[i] = true;
          }
          for (const want of tc.expected?.diagnostics ?? []) {
            const i = diagnostics.findIndex((d, j) => !consumed[j] && matchesDiagnostic(want, d));
            if (i < 0) {
              throw new Error(`${label}: diagnostic not reported:\n  expected: ${JSON.stringify(want)}\n  actual:   ${JSON.stringify(diagnostics)}`);
            }
            consumed[i] = true;
          }
          diagnostics.forEach((d, i) => {
            if (!consumed[i] && d.level === "error") {
              throw new Error(`${label}: unexpected diagnostic ${JSON.stringify(d)}`);
            }
          });
          expect(result.dropped_diagnostics ?? 0).toBe(tc.expected?.dropped_diagnostics ?? 0);
          if (tc.expected === undefined && wantErr) return;

          const expectedOutputs = tc.expected?.outputs ?? {};
          const expectedSignals = tc.expected?.emitted_signals ?? [];

          for (const [key, value] of Object.entries(expectedOutputs)) {
            expect(result.outputs).toHaveProperty(key);
            expectEqual(result.outputs[key], value);
          }
          for (const key of Object.keys(result.outputs)) {
            expect(expectedOutputs).toHaveProperty(key);
          }

          expectEqual(result.emitted_signals ?? [], expectedSignals);
        } finally {
          evaluator.destroy();
        }
      },
    );
  });
}
