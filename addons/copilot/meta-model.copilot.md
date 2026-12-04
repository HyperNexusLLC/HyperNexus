# Meta model reference for Copilot VS Code / Agent Plugin (`addons/copilot`)

> **Important policy note**: In `addons/copilot/` (the VS Code / GitHub Copilot Agent Plugin v1 bundle), `use-meta-model.ps1` intentionally fails closed for Meta subscription OAuth keys per Terms/attestation policy. Use `use-hypernexus.ps1` (`--plugin-dir` + `--excluded-tools bash powershell`) for Copilot's native models with HyperNexus MCP parity tools.

## Active CLI Meta OAuth Path (`copilot-cli`)

For running `meta/muse-wonder-1.0-contributor` and `meta/muse-spark-1.3-contributor` with live Meta OAuth (`~/.pi/agent/auth.json` / `~/.config/muse/auth.json`) in Copilot CLI, use the dedicated **`addons/copilot-cli/`** harness addon (`addons/copilot-cli/meta-model.copilot-cli.md` and `addons/copilot-cli/bin/meta-muse-key.mjs`).

## Parity Tools & Attestation Guard

Native `bash` and `powershell` tools are excluded (`--excluded-tools bash powershell`); shell/code/memory operations route through HyperNexus MCP parity tools with minimal descriptions so `client_attestation_denied` (`403`) is never triggered.
