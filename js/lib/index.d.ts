export type EmittedSignal = {
  name: string;
  args: any[];
};

export type EvaluationResult = {
  outputs: Record<string, any>;
  emitted_signals: EmittedSignal[];
};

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
   * Evaluates a rule with the given input.
   * @param ruleName - Name of the rule to evaluate
   * @param input - Input values for the rule
   * @returns Evaluation result
   */
  evaluate(ruleName: string, input?: Record<string, any>): EvaluationResult;

  /**
   * Asynchronously evaluates a rule with the given input.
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
  pos: Position;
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
   */
  createEvaluator(ruleset: Ruleset | string): Evaluator;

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
