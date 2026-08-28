# CLAUDE.md

See @AGENTS.md — architecture, commands, invariants, and conventions for this
repository live there. Read it before editing.

## Claude Code notes

- `docs/tinkit-design-doc.md` is the normative spec; source comments cite it as
  "§N". Resolve those references there rather than guessing.
- `.commandcode/` is a local agent working directory and is gitignored. Plans
  belong there, not in a global location.
- Before claiming a tool-backed change works, run the binary against
  `fixtures/fixture-python-fastapi` — this repo's history is a run of bugs that
  unit tests passed straight through. Point `TINKIT_HOME` at this repo's
  `.tinkit` first. `GetBinDir` resolves the tool cache under the *scanned*
  tree, so scanning a fixture from here finds no tools and reports security,
  secrets, dependencies and platforms as `not_applicable` — "tool is not
  installed" — while still exiting 0. A 2-second scan means the tools never
  ran; a real one takes about 45 seconds and reports 43 vulnerabilities across
  6 packages, 4 SAST findings, 2 IaC findings, and 1 secret at
  `auth/routes.py:30`.
