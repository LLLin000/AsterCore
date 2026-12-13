# AsterCore

Pure-Go, zero-UI authoritative scientific core for **AsterLab** and **AsterNous**.

## Architecture Pyramid

```
Pure Libraries:  astercore (Pure-Go Science)   +   asterui (90/10 MyGo UI Kit)
                         ▲                                 ▲
Agent Runtime:       AsterNous (Harness SDK)   +   AsterNous/ui (Agent UI)
                         ▲                                 ▲
Application:           AsterLab (Desktop & Mobile Workbench)
```

## Packages

- `scimath`: Quantity-aware dimensional expression evaluator and unit conversions.
- `asterdoc`: AsterML parser, block AST, SciGraph dependency graph, readiness checks, and schedule extraction.
- `astercmd`: Optimistic-locked batch command executor and registry.
- `asterviz`: Pure declarative scientific scene grammar, advisor, resolver, projection, and compiler (no MyGo renderer).
- `schedule`: Planned, actual, and projected timeline solver.
- `analysis`: Pure tabular/scientific analysis primitives.
- `core`: High-level document analysis and diagnostics.
- `vault`: Local vault indexing, live document tracking, and semantic events.
