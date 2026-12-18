export type EmittedSignal = {
  name: string;
  args: any[];
};

export type EvaluationResult = {
  outputs: Record<string, any>;
  emitted_signals: EmittedSignal[];
  diagnostics?: Diagnostic[];
  dropped_diagnostics?: number;
};

/**
 * Represents the severity level of a diagnostic.
 */
export type DiagnosticLevel = "note" | "warning" | "error";

/**
 * A problem found while evaluating a rule. The expression it was reported on
 * evaluates to undefined and evaluation goes on.
 */
export interface Diagnostic {
  level: DiagnosticLevel;
  message: string;
  origin?: string;
}

/**
 * Options for Engine.createEvaluator(). An option left out keeps its default.
 */
export interface EvaluatorOptions {
  diagnostics?: DiagnosticOptions;
}

export interface DiagnosticOptions {
  /** Lowest level recorded in results. Defaults to "error". */
  minLevel?: DiagnosticLevel;
  /** Abort evaluation on the first diagnostic at or above this level. Never by default. */
  failOn?: DiagnosticLevel;
  /** Most diagnostics recorded per evaluation, 100 by default; a negative value means no limit. */
  limit?: number;
}

/**
 * A compiled Nodora ruleset.
 */
export type Ruleset = Record<string, any>;

export interface Evaluator {
  /**
   * Get evaluator id
   */
  getId(): number;

  /**
   * Register a callback for a signal.
   * @param signalName - Name of the signal to listen for
   * @param callback - Callback function to invoke when signal is emitted
   * @returns Evaluator instance for chaining
   */
  on(signalName: string, callback: (...args: any[]) => void): Evaluator;

  /**
   * Evaluates a rule with the given input. Throws a ValidationError if the
   * rule names a schema and the input does not match it, and an
   * EvaluationError if a diagnostic reaches the evaluator's failOn level.
   * @param ruleName - Name of the rule to evaluate
   * @param input - Input values for the rule
   * @returns Evaluation result
   */
  evaluate(ruleName: string, input?: Record<string, any>): EvaluationResult;

  /**
   * Evaluates a rule with the given input, returning a promise. Evaluation
   * still runs synchronously on the calling thread, like evaluate(); errors,
   * including a ValidationError when the input does not match the rule's
   * schema, become rejections instead of being thrown.
   * @param ruleName - Name of the rule to evaluate
   * @param input - Input values for the rule
   * @returns Promise resolving to the evaluation result
   */
  evaluateAsync(
    ruleName: string,
    input?: Record<string, any>,
  ): Promise<EvaluationResult>;

  /**
   * Clean up evaluator resources
   */
  destroy(): void;
}

type BaseType = "string" | "number" | "bool" | "object" | "any";
type ArrayType = `array<${string}>`;
type UnionType = `${string}|${string}`;
export type Type = BaseType | ArrayType | UnionType;

export interface FunctionArgSpec {
  name: string;
  type: Type;
  required?: boolean;
}

export interface RegisterFunctionOptions {
  name: string;
  namespace?: string;
  args?: FunctionArgSpec[];
  returnType: Type;
  /**
   * The implementation. It must return synchronously. Throwing reports an
   * error diagnostic and the call evaluates to undefined; throw a
   * DiagnosticError for another level, or a HaltError to stop evaluation.
   */
  fn: (...args: any[]) => any;
}

/**
 * A position in the source. Lines start at 1, columns at 0.
 */
export interface Position {
  line: number;
  col: number;
}

/**
 * A range in the source, from start up to end.
 */
export interface Span {
  start: Position;
  end: Position;
}

/**
 * An error found while checking a ruleset, such as an undefined symbol.
 */
export interface SemanticError {
  message: string;
  /** Where in the ruleset the error is, when known */
  span?: Span;
}

/**
 * An error in a schema.
 */
export interface SchemaError {
  message: string;
  /** The schema the error is in, as named in CompileOptions.schemas */
  schema: string;
  /** The token the error is at. Empty (start equal to end) at the end of the schema. */
  span: Span;
}

/**
 * A field of the input that does not match the rule's schema.
 */
export interface FieldMismatch {
  /** The field as written in a rule, e.g. input.orders[0].total or input["legacy-id"] */
  path: string;
  /** The path below input: field names and array indexes */
  segments: (string | number)[];
  /** True if a required field is missing; expected and got are then absent */
  missing: boolean;
  /** The type the schema expects, e.g. number or array<Order> */
  expected?: string;
  /** The kind of value given, e.g. string */
  got?: string;
}

/**
 * Thrown by Evaluator.evaluate() when the input does not match the schema the
 * rule names. The rule does not run. The message lists every mismatch.
 */
export class ValidationError extends Error {
  /** The rule that was evaluated */
  rule: string;
  /** The schema type the input was checked against */
  schema: string;
  /** Every mismatch, in the order of the message */
  fields: FieldMismatch[];
}

/**
 * Throw from a registered function to report a diagnostic at the given level.
 * The call evaluates to undefined and evaluation goes on. Any other thrown
 * error is reported at the error level.
 */
export class DiagnosticError extends Error {
  constructor(level: DiagnosticLevel, message: string);
  level: DiagnosticLevel;
}

/**
 * Throw from a registered function to stop evaluation. evaluate() then throws
 * an Error with this message.
 */
export class HaltError extends Error {
  constructor(message: string);
}

/**
 * Thrown by Evaluator.evaluate() when a diagnostic reaches the evaluator's
 * failOn level. The rule's outputs are discarded and no signal listener runs.
 */
export class EvaluationError extends Error {
  /** The diagnostic that aborted evaluation */
  diagnostic: Diagnostic;
}

/**
 * Thrown by Engine.compile(). The message includes the positions, with columns
 * starting at 1.
 */
export class CompileError extends Error {
  /** Position of a syntax error */
  pos?: Position;

  /**
   * Errors in the ruleset or in its schemas.
   */
  errors?: (SemanticError | SchemaError)[];
}

export interface CompileOptions {
  /**
   * Schema sources for rules that name a schema with "for", keyed by a name.
   * All schemas share one namespace, so types declared in one can be used by another.
   */
  schemas?: Record<string, string>;
}

export interface Engine {
  /**
   * Register a custom function. Must be called before the rulesets that use it
   * are compiled and evaluated. Built-in functions cannot be replaced.
   * @param options - Function specification and implementation
   * @returns Engine instance for chaining
   */
  registerFunction(options: RegisterFunctionOptions): Engine;

  /**
   * Compile a ruleset. Throws a CompileError if the source or a schema is not
   * valid, or if a rule names a schema that is not provided.
   * @param src - Source code
   * @param options - Compile options
   * @returns The compiled ruleset.
   */
  compile(src: string, options?: CompileOptions): Ruleset;

  /**
   * Create a new evaluator.
   * @param ruleset - The compiled ruleset, either as the object returned by
   *   compile() or as a JSON string
   * @param options - Evaluator options
   */
  createEvaluator(
    ruleset: Ruleset | string,
    options?: EvaluatorOptions,
  ): Evaluator;

  /**
   * Clean up engine resources. Evaluators created by it keep working.
   */
  destroy(): void;
}

/**
 * Create a new engine.
 * @returns Promise resolving to an Engine instance
 */
export function createEngine(): Promise<Engine>;
