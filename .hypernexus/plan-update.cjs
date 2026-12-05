const fs = require("fs");

// Tick plan items now done
let todo = fs.readFileSync("docs/TODO.md", "utf8");
todo = todo.replace(
	'- [ ] **Demo kit extensions**: add trace-arm chains to the replay page (decision traces as the "why" layer)',
	"- [x] **Demo kit extensions**: decision traces on the replay page (v1.0.89, commit 6a8802f048)",
);
todo = todo.replace(
	"- [ ] **Audit-shaped marketing story** — every claim carries a verifier + date (script outline in `docs/VIDEO_SCRIPT.md` needs the audit framing)",
	"- [x] **Audit-shaped marketing story** — claim\u2192verifier map + cut rules appended to `docs/VIDEO_SCRIPT.md` (2026-12-01)",
);
fs.writeFileSync("docs/TODO.md", todo);

// HANDOFF entry
const entry = [
	"# HANDOFF - Docs consistency + plan + execution round (2026-12-01, v1.0.89)",
	"",
	"- **Docs consistency pass (19 files):** CHANGELOG caught up to 1.0.89 (bridge note for the alpha.258 lapse), ROADMAP current-status section, TODO rewritten as the live plan, 16 docs bannered (9x OUTREACH HOLD per owner 2026-11-27 no-email rule + consensus proof-before-scale; SUPERSEDED on the two old pricing docs; OUTDATED on GO_SIDECAR_API; HISTORICAL on 4 old records; stale-version notice on VERSION_LOCATIONS).",
	"- **Plan created:** docs/ai/planning/PROGRESS_PLAN_2026-12.md — 14-day first-yes-survivable sprint: Pillar 1 money path (Stripe key -> $1 test -> Mercury payout; owner), Pillar 2 proof surface (replay done, demo kit done, traces done, benchmark owner-gated, audit story done), Pillar 3 pilot (owner). Dec-15 success criteria + cut list.",
	"- **Executed this round:** decision-traces section on /dashboard/session-replay (trace-arm chains = intent->actions->effects; honest offline/empty states) + audit-shaped shooting notes on docs/VIDEO_SCRIPT.md (claim->verifier map, cut rules, no prices without Robert's sign-off). Verified 162/162 vitest, 102/102 smoke, live.",
	"- **Ops note (learned twice — remember):** the dashboard watchdog is `python scripts/watchdog.py` (no port to kill!). To rebuild the dashboard cleanly: kill the python watchdog PIDs first (else it respawns the dashboard mid-build and .next-build locks with EBUSY), stop :7779, build, restart watchdog. Also inline `powershell` commands get mangled by the hypa shim quoting — use a .ps1 script file.",
	"",
	"",
].join("\n");
const s = fs.readFileSync("HANDOFF.md", "utf8");
fs.writeFileSync("HANDOFF.md", entry + s);
console.log("TODO + HANDOFF updated");
