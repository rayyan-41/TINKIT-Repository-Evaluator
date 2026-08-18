# Tinkit

Deterministic repository analysis toolkit for LLMs and humans.

Tinkit analyzes code repositories using established open-source static analysis tools and produces structured JSON + Markdown output. Every fact traces back to a named, versioned tool. No proprietary logic, no LLM calls, no telemetry.

## Installation

### Binary (recommended)

Download from [Releases](https://github.com/rayyan-41/Tinkit/releases):

```bash
# Linux
curl -L https://github.com/rayyan-41/Tinkit/releases/latest/download/tinkit-linux-amd64 -o tinkit
chmod +x tinkit
sudo mv tinkit /usr/local/bin/

# macOS
curl -L https://github.com/rayyan-41/Tinkit/releases/latest/download/tinkit-darwin-arm64 -o tinkit
chmod +x tinkit
sudo mv tinkit /usr/local/bin/
```

### Docker

```bash
docker pull ghcr.io/rayyan-41/tinkit:latest
docker run -v $(pwd):/repo ghcr.io/rayyan-41/tinkit check --path /repo
```

### Build from source

```bash
git clone https://github.com/rayyan-41/Tinkit.git
cd Tinkit
make build
```

## Quick Start

```bash
# 1. Initialize: download tools, create config + lockfile
tinkit init

# 2. Fast probe: detect languages, frameworks, applicability
tinkit check

# 3. Full analysis: run all applicable tools
tinkit scan

# 4. Compare two scans
tinkit diff
```

## Commands

| Command | Description |
|---------|-------------|
| `tinkit init [--with-codeql] [--yes]` | Download and verify tool binaries |
| `tinkit check [--path <dir>]` | Fast probe: detect languages, frameworks, ORMs, IaC |
| `tinkit scan [--mode auto\|fast\|complete]` | Full analysis run |
| `tinkit diff [ref1] [ref2]` | Compare two scan runs |
| `tinkit --upgrade` | Update tool versions |

## Output

Tinkit produces:

- `tinkit.check.json` — applicability table, language stats, code organization
- `tinkit.json` — manifest with category pointers and counts
- `tinkit.md` — index/table of contents
- `.tinkit/latest/` — category shard files (security, secrets, dependencies, etc.)
- `.tinkit/runs/` — archived scan history

## Configuration

`tinkit.config` (YAML):

```yaml
mode: auto          # auto | fast | complete
exclude:
  - vendor/
  - node_modules/
stages:
  security: true
  secrets: true
  sca: true
  platforms: true
  db: true
  api: true
  call_graph: true
```

## What Tinkit Analyzes

| Category | Tool | What it finds |
|----------|------|---------------|
| Security | Semgrep | SAST vulnerabilities, CWEs |
| Secrets | TruffleHog | Hardcoded keys, tokens, passwords |
| Dependencies | OSV-Scanner | CVEs in packages |
| Platforms | Checkov | IaC misconfigurations |
| Database | ORM introspect | Table schemas, relationships |
| API | Framework extract | Endpoints, methods, auth |
| Call graph | Semgrep | Function call edges |
| Git history | git log | Recent commits, changes |

## License

MIT
