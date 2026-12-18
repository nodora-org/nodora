# Nodora

![GitHub last commit (branch)](https://img.shields.io/github/last-commit/nodora-org/nodora)
![GitHub License](https://img.shields.io/github/license/nodora-org/nodora)
![GitHub Tag](https://img.shields.io/github/v/tag/nodora-org/nodora)

> This project is under active development. Breaking changes may occur without notice.

Nodora is a declarative rule engine focused on readable, maintainable business rules. 
Source is **compiled** into a portable ruleset and then 
**evaluated** against JSON input.

[Read the documentation](https://nodora.org/docs) | [Examples](./examples)

## Installation

### Linux / macOS

```sh
curl -fsSL https://nodora.org/install.sh | bash
```

### Windows

```powershell
irm https://nodora.org/install.ps1 | iex
```

### Build from source

Building from source requires **Go 1.24+**.

```sh
git clone https://github.com/nodora-org/nodora.git
cd nodora
make build
```

The binary is written to `build/nodora`.

## Quick start

Write a rule to a file, `approval.ruleset`:

```text
rule AccountApproval {
    out approved = input.age >= 18
}
```

Compile it:

```sh
nodora compile -f approval.ruleset -o approval.json
```

Evaluate it against a JSON input:

```sh
echo '{"age": 21}' | nodora eval -f approval.json --stdin
```

```json
{
  "outputs": { "approved": true },
  "emitted_signals": []
}
```

## Testing rules

Put test cases for `approval.ruleset` in `approval.test.json`:

```json
[
  { "name": "adult is approved", "input": { "age": 21 }, "expected": { "outputs": { "approved": true } } },
  { "name": "minor is rejected", "input": { "age": 16 }, "expected": { "outputs": { "approved": false } } }
]
```

Run them:

```sh
nodora test approval.ruleset
```

To run every test under a directory, pass the directory instead, e.g. `nodora test ./rulesets`.

A case can also set:

- `expected.emitted_signals`: signals that must be emitted, in this order.
- `expected.diagnostics`: diagnostics that must be reported, each matched by any of `level`, `origin` (the function, operator or path that reported it) and `message` (a substring). Every level is recorded, so any diagnostic can be expected.
- `err`: `true` to expect an evaluation error, or a string the error message must contain. An error diagnostic counts, and `expected` is still checked if present.
- `rule`: the rule to run, when the ruleset has more than one.
- `strict`: `true` to fail on any output or signal that isn't listed. `--strict` turns this on for every case.

Outputs and signals that aren't listed are ignored unless the case is strict. An error diagnostic that isn't expected fails the case.

## Diagnostics

A rule keeps evaluating when something goes wrong at runtime. The expression that failed evaluates to undefined, like a missing input field, and a diagnostic records what happened. Each diagnostic has a level:

- `note`: expected with dynamic data, such as a value of the wrong type (`input.x * 2` with a string) or a field access into null.
- `warning`: defined but suspicious, such as a division by zero.
- `error`: an operation failed although its values have the right types, such as `int("abc")`, or a host function failed.

By default only errors are recorded, in the result's `diagnostics`, and nothing aborts. Sending `approval.ruleset` an age as a string is a type mismatch, a note: `approved` is undefined and left out of the outputs, and `--diagnostic-level 1` shows why:

```sh
echo '{"age": "21"}' | nodora eval -f approval.json --stdin --diagnostic-level 1
```

```json
{
  "outputs": {},
  "emitted_signals": [],
  "diagnostics": [
    {
      "level": "note",
      "message": "operator '>=' cannot be applied to string \"21\" and number 18",
      "origin": "gte"
    }
  ]
}
```

`--fail-on 1` would abort evaluation on it instead, discarding the outputs: `--fail-on` aborts on the first diagnostic at or above its level. Both flags take a level by number (`1` note, `2` warning, `3` error) or by name. At most 100 diagnostics are recorded per evaluation, and the rest are counted in `dropped_diagnostics`; `--diagnostic-limit` changes that, with `0` for no limit.

## Development

```sh
make clean      # remove build artifacts
make test       # run the full test suite
make build      # build the CLI into build/
```

## License

Licensed under the [Apache License 2.0](./LICENSE).