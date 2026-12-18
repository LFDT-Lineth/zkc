# ZkC Architecture

ZkC follows a relatively standard compiler organisation with a
_front-end layer_, an _intermediate representation layer_ and,
finally, a _backend layer_:

- **[Front End](docs/ZKC_ARCHITECTURE_AST.md)** — parses ZkC source files,
  links cross-file references, type-checks, validates control flow, and
  emits a fully resolved Abstract Syntax Tree (AST).

- **[Intermediate Representation](docs/ZKC_ARCHITECTURE_IR.md)** — lowers the
  AST into a simple register-machine IR, vectorizes the flat instruction
  stream into VLIW-style bundles, and optionally splits wide registers to
  fit within the target field's bandwidth.

- **[Arithmetization Layer](docs/ZKC_ARCHITECTURE_AIR.md)** — compiles the
  vectorized IR into vanishing constraints, range constraints, and lookup
  arguments that form the final arithmetized circuit.

## Sharded execution

The interpreter and GoGen emit a boot checkpoint at step zero, then tick
the sharding clock on each entry to the selected pivot function. Only the
initial entry is a boot event. If `main` is the pivot and the first interval
is one, both checkpoints occur before the first instruction, so the first
trace shard has no execution steps.
