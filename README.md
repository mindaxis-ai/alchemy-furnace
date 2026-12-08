<div align="center">
  <img src="docs/assets/alchemy-furnace-logo.png" alt="Alchemy Furnace logo" width="220" />

  <h1>Alchemy Furnace · 炼丹炉</h1>

  <p>A desktop workspace for building and using Dao Agents.</p>

  <p>
    <a href="#why-alchemy-furnace">Why Alchemy Furnace</a> ·
    <a href="#what-it-does">What it does</a> ·
    <a href="#conversation-orchestration">Conversation architecture</a> ·
    <a href="#get-started">Get started</a> ·
    <a href="#local-development">Development</a>
  </p>

  <p><a href="README.zh.md">中文</a> · <a href="https://mindaxis-ai.pages.dev/alchemy-furnace/">Website</a> · <a href="https://github.com/mindaxis-ai/alchemy-furnace">GitHub</a></p>
</div>

---

## Why Alchemy Furnace

Most agents can complete a task. Far fewer make you feel that there is **someone** on the other side.

Alchemy Furnace explores more than a static character sheet. How can an agent develop recognisable habits of expression, values, knowledge preferences, emotional cadence, and ways of relating? When two—or several—very different personalities are fused, what new individual emerges: one that inherits its sources, but cannot be reduced to their sum?

“A sense of personhood” is not imitation, and it is not a handful of personality labels. It comes from reusable, adjustable language patterns that remain visible across conversations: someone precise and restrained; someone warm, energetic, and relentlessly curious; someone who turns disorder into structure. Alchemy Furnace distils those patterns into composable **Elixir Pills**, which **Dao Agents** can take, collide with, and grow through.

> The question is not whether an agent can resemble a person. It is: when different people meet and influence one another, who might they become?

## What it does

- **Distil language patterns** — Turn a way of speaking, a skill tendency, or a personality trait into a structured Elixir Pill. Write one by hand or use Nuwa Distillation to extract a reviewable draft from source material.
- **Shape Dao Agents** — Give an agent a name, profile, avatar, base personality, model, and pill bindings, then build a conversational identity that can keep evolving.
- **Fuse personalities** — Use weights and order to let multiple pills interact. Fusion is not just joining settings; it is a way to observe how traits coordinate, conflict, and produce something emergent.
- **Talk and hold roundtables** — Develop a one-to-one relationship with an agent, or bring several together around a topic to see their different voices and dynamics.
- **Orchestrate conversation in layers** — Each turn passes through semantic understanding, response direction, persona-aware generation, and natural language refinement. Small questions stay short. Complex tasks receive more room. Persona and pill capabilities shape drafting and voice refinement, but do not participate in intent analysis or length decisions.
- **Validate the final reply** — Humanizer removes stock openings, repeated summaries, forced patterns, and customer-service endings while being instructed to preserve the person's meaning and voice. Deterministic checks cover mechanically verifiable invariants such as numbers, URLs, code, response limits, and prompt leakage before any reply is sent.
- **Keep synthesis traceable** — Pills, bindings, and fusion origins are recorded. Go orchestrates and caches; the Python engine performs structured synthesis and OpenAI-compatible model calls.

- **Install and use Skills** — Import a local Skill ZIP into the shared library or add a `SKILL.md` to a single agent. Enable the shared Skill for an agent, then use its full name in a request or start with `/skill name`. Imported scripts are never executed.
- **Connect tools and review plans** — Connect a Streamable HTTP MCP server, allow tools per agent, and map a subset to each Skill. Review proposed tool calls step by step in chat.
- **Use memory and local references** — Manage memories per agent, import reference text for retrieval with citations, and review run summaries and message feedback.
- **Schedule work and resume chat** — Schedule one-time or daily tasks in your local time while the desktop app is running. External tool actions wait for approval. Polish a draft in its original language or continue a supported interrupted chat run.

## Conversation orchestration

![Alchemy Furnace conversation orchestration architecture](docs/assets/conversation-orchestration.en.svg)

Alchemy Furnace divides reply production into four stages with separate responsibilities. `SemanticUnderstanding` and `ResponseBudget` move through LangGraph as structured state, so the person's model does not have to infer intent, control length, and maintain a persona in the same step.

1. **Semantic understanding** combines the current message with recent dialogue. It identifies intent, task type, affect, explicit constraints, and unresolved ambiguity, then returns a structured semantic result.
2. **Response direction** applies deterministic policy to that result. It sets the target length, hard character and sentence limits, model Token budget, list permission, and group speaker allocation.
3. **Persona-aware generation** produces the substantive answer within that budget. Its prompt context contains the persona, pill capabilities, memory, dialogue examples, established facts, and other information relevant to content generation.
4. **Natural language refinement** uses Humanizer to edit expression under explicit constraints. It is instructed to remove templated openings, forced parallel structures, repeated conclusions, and customer-service closers while retaining facts, position, numbers, URLs, code structure, and the person's own cadence. Final deterministic checks cover only properties the program can verify mechanically.

A normal one-to-one turn usually makes three model calls: semantic understanding, the person's draft, and natural language refinement. The director is deterministic local code and does not add another model call. An open-ended group conversation adds one Supervisor call to choose speakers. Direct mentions, all-member requests, and roll calls use deterministic routing.

If semantic understanding is unavailable, local rules produce the semantic result and response budget. Humanizer output must pass final validation. A returned edit that changes a protected number or URL, breaks a code fence, leaks a prompt, or exceeds the budget is retried at most once. A Humanizer call error skips that retry and immediately attempts the constrained persona draft. The fallback draft is validated too; if it is still unsafe, the turn fails instead of sending it.

People know which pills they have consumed in Alchemy Furnace and answer truthfully when asked. In ordinary conversation, pills supply capabilities and expressive tendencies. They do not make someone identify as a Daoist or default to archaic, cultivation-themed speech.

## Core concepts

| Concept | Meaning |
| --- | --- |
| **Elixir Pill** (金丹) | A structured recipe for a language pattern or capability: an expressive style, a thinking habit, a knowledge preference, or a personality tendency. |
| **Dao Agent** (道人) | The product term for a conversational person with a name, personality, model, and pill bindings. In conversation, they are a specific person speaking as themselves. |
| **Binding** (服丹) | Attaches a pill to an agent and tunes its influence with `weight` (0–10) and `sort_order`. |
| **Synthesis** (合成) | Refines an agent’s base nature and bound pills into the system prompt and behavioural rules used in conversation. |
| **Fusion Pill** (融合金丹) | A new pill distilled from several pills, retaining its source and version history. |

## How it works

```text
Your material, observations, and ideas
                 │
                 ▼
      Distil Elixir Pills ──→ Fuse new possibilities
                 │                       │
                 ▼                       ▼
          Agents take pills ───────→ A distinct personality
                 │
                 ▼
     Conversations / roundtables / observation
```

Alchemy Furnace is a **Wails desktop application**. It runs a Go gateway, Python language engine, and static Next.js UI locally; data is stored in a SQLite file in the user configuration directory by default. Model calls use the OpenAI-compatible endpoint configured in Settings.

## Get started

Download the installer from [GitHub Releases](https://github.com/mindaxis-ai/alchemy-furnace/releases/latest). The project was created by [yusanwen-code](https://github.com/yusanwen-code).

| Platform | Installer |
| --- | --- |
| macOS Apple Silicon | `AlchemyFurnace-mac-arm64.dmg` |
| macOS Intel | `AlchemyFurnace-mac-x64.dmg` |
| Windows x64 | `AlchemyFurnace-Setup.exe` |

1. Install and open Alchemy Furnace. Go to **Settings** to configure a model provider, API key, base URL, and default model.
2. Create, distil, or reuse an Elixir Recipe. Craft a Pill from its recipe, then let a Dao Agent consume it to gain an ability.
3. In the agent's settings, enable Skills and configure memory, reference documents, or MCP tools as needed.
4. Open a one-to-one chat or a roundtable. Create scheduled tasks and view their results from the agent's detail page.

The app stores its SQLite database locally and encrypts model API keys. Model calls use the configured provider. To upgrade, open **Settings → About → Check for updates**. See the [desktop guide](docs/deployment.md) for installation, data locations, backups and diagnostics.

## Local development

The supported product is the Wails desktop app. The standalone web UI, Go `serve` and Docker Compose are development and diagnostics tools.

Use Go 1.25, Python 3.11 for the test environment, Node.js 22, and pnpm 10.8.1 to match CI. Install Wails v2.14.0 for desktop packaging.

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.14.0
make desktop-package PLATFORM=darwin-arm64 VERSION=dev
make test
cd frontend && pnpm lint && pnpm test
```

Choose `darwin-arm64`, `darwin-amd64`, or `windows-amd64` on the matching build environment. Packages are written under `backend/go/build/dist/`. Use [Wails desktop acceptance](docs/deployment/desktop-release.md) to verify window behavior, exports, embedded Python and updates.

## Repository layout

```text
backend/go/       Go API gateway, Wails entry point, data access, and services
backend/python/   FastAPI language engine, distillation, and LLM calls
frontend/         Next.js + React + Tailwind desktop UI
scripts/          Development, runtime build, desktop packaging, and checks
docs/             Architecture, deployment, operations, and design docs
specs/            Feature specifications and data contracts
```

## Further reading

- [System architecture](docs/architecture.md)
- [Desktop release process](docs/deployment/desktop-release.md)
- [Frontend notes](docs/frontend.md)
- [Agent guide](docs/desktop-agent.md)
- [Internal API](docs/api.md)
- [中文 README](README.zh.md)

## License

This project uses the repository’s [custom license](LICENSE). Personal, educational, and non-commercial use is allowed by default; commercial use requires the author’s prior written approval.

© yusanwen-code · Alchemy Furnace
