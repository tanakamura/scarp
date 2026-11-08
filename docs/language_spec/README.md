# SCARP language specification

**Version 1, frozen on 2026-11-06 (git tag `spec-v1`).** The rules, the AST and the examples in
[examples/specs](../../examples/specs/README.md) do not change in v1. A fix to an implementation follows them; a
change of the language starts version 2.

Amendments to v1. Each adds a guarantee and changes no rule: a valid program stays valid with the same meaning.

- 2026-11-06, SPEC-memory-sharing: no access of shared memory moves across a call, so a C function
  that orders memory (pthread, `__atomic`) orders the accesses around its call
  ([memory/ok-6](../../examples/specs/memory/ok-6.scarp)).

Rules have stable `SPEC-...` ids; [examples/specs](../../examples/specs/README.md) has a
minimal accepted, rejected or trapping program for many of them.

## Syntax

| Document | Content |
|---|---|
| [syntax-to-ast.md](syntax-to-ast.md) | Source → AST: tokens, tab-indented lines and blocks, comments, grammar, precedence, keywords, every form |
| [scarp.asdl](scarp.asdl) | The AST: constructor and field names |
| [operators.md](operators.md) | Operators, `cvt`, index types, literal folding, type inference, scope and redefinition |

## Meaning

| Document | Rules |
|---|---|
| [values-and-storage.md](values-and-storage.md) | automatic views, `@`/`&`/`*`/`$`, assignment, let and parameters, copies, literals, constants |
| [expressions.md](expressions.md) | evaluation order, integer and boolean operations, traps |
| [types-and-memory.md](types-and-memory.md) | type kinds, records, generics, enums, unions, layout, const |
| [aggregates.md](aggregates.md) | fields, indexing, slices, subslice, slice literals, strings |
| [memory.md](memory.md) | lifetimes, pointer operations, undefined behavior, memory shared between threads (`rmb`, `wmb`, `mb`) |
| [control-flow.md](control-flow.md) | blocks, if, while, match, defer, scope exit, reachability |
| [modules.md](modules.md) | compilation units, mod/source, paths, use, pub, module identity |
| [symbols-and-calls.md](symbols-and-calls.md) | namespaces, function targets, data the program defines, calls, calls with `...`, C linkage |
| [floating_point.md](floating_point.md) | float literals, rounding, NaN, conversions |
| [attributes.md](attributes.md) | align, noreturn, returns_twice, inline |

Target representation (sizes, ABI, floating-point environment) is in
[target ABI](../implementation_note/target-abi.md).
