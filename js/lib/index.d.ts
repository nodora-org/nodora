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
   * Register a callback for a signal
   * @param signalName - Name of the signal to listen for
   * @param callback - Callback function to invoke when signal is emitted
   * @returns Evaluator instance for chaining
   */
  on(signalName: string, callback: (...args: any[]) => void): Evaluator;

  /**
   * Evaluates a rule with the given input
   * @param ruleName - Name of the rule to evaluate
   * @param input - Input values for the rule
   * @returns Evaluation result
   */
  evaluate(ruleName: string, input?: Record<string, any>): EvaluationResult;

  /**
   * Asynchronously evaluates a rule with the given input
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
 * Thrown by Engine.compile(). The message includes the positions, with columns
 * starting at 1.
 */
export class CompileError extends Error {
  /** Position of a syntax error */
  pos?: Position;

  /** Semantic errors, in case there are any */
  errors?: { message: string; span?: { start: Position; end: Position } }[];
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
   * Compile a ruleset. Throws a CompileError if the source is not valid
   * @param src - Source code
   * @returns The compiled ruleset. It holds references to functions, not the
   *   functions themselves: they are provided by the engine it is evaluated with
   */
  compile(src: string): Ruleset;

  /**
   * Create a new evaluator, which calls this engine's functions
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
 * Create a new engine
 * @returns Promise resolving to an Engine instance
 */
export function createEngine(): Promise<Engine>;
