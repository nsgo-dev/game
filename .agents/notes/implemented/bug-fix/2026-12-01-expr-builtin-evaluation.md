# Agent Note: Keep expression builtins authoritative at evaluation

Status: implemented

## Problem

`pkg/expr` documented `floor`, `round`, `abs`, `min`, `max` and `clamp` as builtins that could not be replaced, but evaluation looked in `Env.Funcs` before using the parsed function. A runtime environment could therefore silently replace a builtin and change a formula's result.

## Decision

Each call node records whether its function came from the builtin registry created during `Parse`. Evaluation uses that parsed builtin for every builtin call and permits `Env.Funcs` to override only custom functions. The parser passes the same registry to call parsing, so the runtime marker cannot drift from the names and signatures used for type checking.

## Alternatives considered

- Keep checking a second hard-coded list of builtin names in the evaluator. This is shorter, but a future builtin added to the registry could become replaceable accidentally, so the registry itself supplies the marker.
- Reject every same-named entry in `Env.Funcs` during evaluation. This would make environments harder to compose and would change the existing custom-function override contract, so only builtins remain protected.

## Consequences

Expressions retain the documented stable builtin behavior even when an environment map contains same-named entries. Custom functions continue to use `Env.Funcs` for runtime binding. The call node carries one immutable boolean, and tests exercise all six builtins plus a custom override both sequentially and under concurrent evaluation.
