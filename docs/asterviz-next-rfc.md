# AsterViz Next — Scientific Generative Runtime RFC

> **Status**: Phase 01 (Unify) Active  
> **Scope**: `AsterCore/asterviz`, `AsterCore/vizui`, `AsterUI/agent`, `AsterNous/ui`, `AsterLab`

## 1. Core Design Principle

AsterViz is **not** a collection of hard-coded experiment designers (`ImmunofluorescenceDesigner`, etc.), nor a chat-only card renderer. It is the shared **declarative scientific visual language & reactive runtime** across Chat, Notebook, Run, and Analysis:

- **Small set of orthogonal primitives** rather than dozens of bespoke widgets.
- **Separation of scientific facts vs UI state**: `$doc.<id>.<field>` references authoritative AsterML objects via `astercmd`; `$state.*` / `$derived.*` handle local exploration and ephemeral UI selection (`selected_id`) with 0 LLM calls.
- **Separation of scientific relations vs visual layout**: SEP (`sequence`, `parallel`, `association`, `alignment`) expresses scientific structure; layout (`row`, `column`, `grid`, `wrap`, `overlay`) + `WidgetSize` project it cleanly across desktop (`1280px`), docked (`400px`), and mobile (`402×874`).

## 2. iOS-Inspired Widget Size Classes (`WidgetSize`)

Every AsterViz scene supports 4 deterministic projection sizes unified with `DensityLevel`:

| `WidgetSize` | `DensityLevel` | Contract | Rendered Content |
|---|---|---|---|
| `inline` | `micro` | Single-line pill (`24–28px` high) | Title + primary KPI + constraint status + expand button |
| `small` | `compact` | Narrow tile (`MinWidth(168)`, 2-up grid in turns) | Single focus: primary SVG vessel / KPI + at most 1 primary stepper |
| `medium` | `body` | Default full-width turn card | Parameter steppers + derived KPIs + `labsticker` SVG vessels + constraints |
| `large` | `operate` | Expanded scientific workbench | Full node tree + large SVG vessels + `transfers` + `annotations` + full matrix |

Users can switch `inline ↔ small ↔ medium ↔ large` locally with 0 LLM calls, and collapsed/narrow contexts automatically demote secondary scenes.

## 3. Dual Output Channels & 4-Tool Invariant

1. **Inline Generative UI** (`asterviz-inline` / `PartInlineViz`): lightweight diagrams/comparisons inside prose without creating a persisted Scene or document transaction.
2. **Native `viz` Tool** (`PartScene`): persisted `SceneDocument` with monotonic `Revision`, 0-LLM local patching, cross-turn state injection, and lossless `CompileToAsterML()` via `astercmd`.
3. **4 Orthogonal Tools preserved**: `read`, `edit`, `calc`, `viz`.

## 4. Shared Module Boundary (Zero New Repos)

- `AsterCore/asterviz` — Pure-Go Scene Language, validation, atomic `PatchInput`, typed state, generic bindings, `WidgetSize`, lossless `CompileToAsterML`. (`AsterCore/go.mod` keeps `gopkg.in/yaml.v3` ONLY.)
- `AsterCore/vizui` — Independent Go submodule (`AsterCore` + `AsterUI` + `MyGo`) hosting `labsticker` SVG vessels and the unified `RenderInteractiveSceneCard` consumed by both `AsterNous/ui` and `AsterLab`.

## 5. Five-Phase Roadmap

1. **Phase 01 · Unify**: Fix 7 state/serialization/attribution/error bugs, ship `WidgetSize` (`inline`/`small`/`medium`/`large`), create `AsterCore/vizui` shared renderer with `labsticker` SVGs.
2. **Phase 02 · Compose**: Flat component adjacency list (`row`/`column`/`grid`/`wrap`/`overlay`), SEP responsive layout, `repeat`/`facet` data-driven rendering.
3. **Phase 03 · React**: Typed `State` (`bool`, `enum`, `selection`, `collection`, `$doc` ref) + full property bindings.
4. **Phase 04 · Author**: Direct node selection -> LLM context, in-place property editing, `astercmd` round-trip sync.
5. **Phase 05 · Generate + R6 Benchmark**: `asterviz-inline` streaming channel + 6+2 cross-domain LLM generalization benchmark.
