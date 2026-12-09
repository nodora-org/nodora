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
- `err`: `true` to expect an evaluation error, or a string the error message must contain.
- `rule`: the rule to run, when the ruleset has more than one.
- `strict`: `true` to fail on any output or signal that isn't listed. `--strict` turns this on for every case.

Outputs and signals that aren't listed are ignored unless the case is strict.

## Development

```sh
make clean      # remove build artifacts
make test       # run the full test suite
make build      # build the CLI into build/
```

## License

Licensed under the [Apache License 2.0](./LICENSE).