---
version: "0.1.2"
level: auto
processes:
  design: auto
  implementation: auto
  testing: auto
  documentation: auto
  deployment: assist
components:
  main.go: auto
  internal: auto
  Makefile: assist
  README.md: auto
  llm.md: auto
  screenshot.png: auto
---

This format is based on [AI-DECLARATION.md](https://ai-declaration.md/en/0.1.2).

## Notes

- Runwhiz was built with autonomous AI coding agents under human direction. The
  reconstructed engineering log in `llm.md` documents the design, investigation,
  implementation, testing, and fixes produced during that process.
- AI agents generated the design, implementation, tests, and documentation,
  including `main.go`, `internal/` and `llm.md`.
- The README, the TUI screenshot, and the cross-building `Makefile` were produced
  with AI assistance as well.
- A human prompted the agents, directed the work, and made all commits.
