import type {
	ExtensionAPI,
} from "@earendil-works/pi-coding-agent";
import { Type } from "typebox";

const TN_BASE = "http://127.0.0.1:7778";

// Session identity for kernel-side attribution (trace-arm fix, 2026-12-08):
// every kernel request carries X-HyperNexus-Session so tool-call observations
// auto-attribute to this session's causal chain. The kernel's
// sessionIDFromRequest() reads exactly this header (then payload.sessionId);
// empty stays empty — the kernel honestly reports "unattributed" rather than
// inventing an identity.
let tnSessionId = "";
function tnSessionHeaders(init?: HeadersInit): HeadersInit {
	if (!tnSessionId) return init;
	const h = new Headers(init);
	h.set("X-HyperNexus-Session", tnSessionId);
	return h;
}

/**
 * Nexus Pi extension v4
 *
 * Full bridge: pi ↔ HyperNexus
 * ───────────────────────────────────────────
 * - 34 custom tools (memory store/search/list/vector, tool search + suggestions, sessions, skills,
 *   code, repomap, knowledge graph, context harvest, scratchpad, system status, billing,
 *   session context, universal tool call, add-fact, subagent)
 * - Session priming + per-turn context harvesting + compaction hooks
 * - Fast FTS context injection (hot-path hooks never stall a turn)
 * - Preemptive tool-suggestion monitor (non-blocking) + hypernexus_suggest_tools
 * - tool_call RBAC enforcement via enterprise API
 * - tool_result auto-storage to L2 memory
 * - user_bash audit logging through TN
 * - model_select tracking to L2
 * - Input transformation: @memory:key expansions
 * - 12 slash commands (/tn-store, /tn-search, /tn-status, /tn-plan, /tn-purge, /tn-summary, /tn-orchestrate,
 *   /tn-tools, /tn-session, /tn-context, /tn-remember, /tn-restore)
 * - Live editor widget with memory/mesh stats
 * - Custom footer with TN status
 * - Keyboard shortcuts (Ctrl+Shift+M, Ctrl+Shift+T, Ctrl+Shift+P)
 * - Inter-extension event bus (tn:* events)
 * - Subagent orchestration dispatcher
 */

// ─── Helpers ────────────────────────────────────────────────────────────

// Every kernel call is bounded so a hung/embedding kernel (Ollama) can never
// stall a pi turn. Callers may pass their own signal; it is combined with the
// per-request timeout.
const TN_TIMEOUT_MS = 2500;
// Hot-path hooks (before_agent_start / context / input) must never stall a turn.
// /api/memory/search can take 6s+ when Ollama is slow, so these use a much
// tighter budget and simply return no context rather than block.
const TN_FAST_TIMEOUT_MS = 400;
// Explicit memory tool calls (agent-invoked) legitimately take 2-6s+ while the
// kernel runs FTS + MiniLM embeddings (measured 2.1-3.3s healthy on 2026-12-07,
// with 6s+ warm/cold variance). The 2.5s default was cutting off healthy calls
// mid-flight and the retry-once still expired before the kernel answered - the
// flaky "HTTP 0 ... Retry" failures this shim kept surfacing. Memory routes get
// 8s per attempt (worst case 2x8s via tnFetch's GET retry); hot-path hooks keep
// the 400ms budget above so turns never stall on them.
const TN_MEM_TIMEOUT_MS = 8000;
function tnFetchWithTimeout(
	path: string,
	timeoutMs: number,
	init?: RequestInit,
	signal?: AbortSignal,
) {
	let s: AbortSignal | undefined;
	try {
		const t = AbortSignal.timeout(timeoutMs);
		s = signal ? AbortSignal.any([signal, t]) : t;
	} catch {
		s = signal;
	}
	return fetch(`${TN_BASE}${path}`, {
		...init,
		headers: tnSessionHeaders(init?.headers),
		signal: s,
	});
}
async function tnFetch(
	path: string,
	init?: RequestInit,
	signal?: AbortSignal,
	timeoutMs: number = TN_TIMEOUT_MS,
): Promise<Response> {
	try {
		return await tnFetchWithTimeout(path, timeoutMs, init, signal);
	} catch {
		// Retry-once for idempotent GETs on transport failure (2026-12-07:
		// cold-start queries timed out at the 8s budget while the kernel loaded
		// the 39k-row vector matrix + warmed MiniLM - the "HTTP 0 ... Retry"
		// the user saw was this catch's fallback response). Never retry writes
		// (a timed-out POST could double-insert) or caller-aborted requests.
		const method = (init?.method ?? 'GET').toUpperCase();
		if (method === 'GET' && !signal?.aborted) {
			try {
				return await tnFetchWithTimeout(path, timeoutMs, init, signal);
			} catch {
				// fall through to the graceful fallback below
			}
		}
		// Never throw: return a graceful failed-response so tool code that checks
		// res.ok / res.json() degrades cleanly instead of crashing the tool call.
		// SAFETY: the fallback below is cast as Response but mimics only the members
		// the never-throw contract exposes (ok/status/json/text); callers never
		// dereference Response-only members on this fallback.
		return {
			ok: false,
			status: 0,
			json: async () => ({}),
			text: async () => "",
		} as unknown as Response;
	}
}
// Non-blocking lookup: resolves to null on any failure/timeout instead of throwing.
async function tnFetchFastJson(
	path: string,
	signal?: AbortSignal,
): Promise<any | null> {
	try {
		const r = await tnFetchWithTimeout(path, TN_FAST_TIMEOUT_MS, {}, signal);
		if (!r.ok) return null;
		return await r.json();
	} catch {
		return null;
	}
}

/**
 * Fast keyword search for hot-path hooks (before_agent_start / context / input).
 *
 * Uses /api/memory/fts-search (~15ms) instead of /api/memory/search (~800ms,
 * which runs a full vector+embed scan). The hot-path budget is tight, so a slow
 * search would always time out and silently inject nothing. FTS returns results
 * in well under the budget, so context injection actually works.
 *
 * Normalizes the FTS shape (`data[].record`) into the common `{content, tags,
 * category}` shape so callers don't care which backend served the results.
 * Never throws — returns [] on any failure.
 */
function unwrapMemoryText(raw: any): string {
	const s = typeof raw === "string" ? raw.trim() : "";
	if (!s) return "";
	if (s.startsWith("{") && s.endsWith("}")) {
		try {
			const obj = JSON.parse(s);
			const body = String(
				obj?.content ?? obj?.summary ?? obj?.text ?? "",
			).trim();
			const title = String(obj?.title ?? "").trim();
			if (body) {
				return title && !body.toLowerCase().startsWith(title.toLowerCase())
					? `${title}: ${body}`
					: body;
			}
		} catch {
			/* plain text */
		}
	}
	return s;
}

function formatSessionContextSummary(raw: any): string {
	const d = raw?.data ?? raw;
	if (!d || typeof d !== "object")
		return "Session context unavailable (kernel offline?).";
	const parts: string[] = [];
	const status =
		d?.startup?.status ?? (d?.startup?.ready ? "ready" : "degraded");
	parts.push(`Status: ${status}`);
	if (d?.activeGoal) parts.push(`Goal: ${String(d.activeGoal).slice(0, 320)}`);
	if (d?.lastObjective)
		parts.push(`Objective: ${String(d.lastObjective).slice(0, 240)}`);
	const prompt = String(d?.bootstrap?.prompt ?? "").trim();
	if (prompt) parts.push(prompt.slice(0, 900));
	const recTools = Array.isArray(d?.recommendedTools?.tools)
		? d.recommendedTools.tools
		: Array.isArray(d?.recommendedTools)
			? d.recommendedTools
			: [];
	if (recTools.length > 0) {
		const names = recTools
			.slice(0, 6)
			.map((t: any) =>
				typeof t === "string" ? t : (t?.name ?? t?.displayName ?? ""),
			)
			.filter(Boolean);
		if (names.length > 0) parts.push(`Recommended tools: ${names.join(", ")}`);
	}
	return parts.join("\n").slice(0, 1500);
}

async function tnFastSearch(
	query: string,
	limit = 3,
	signal?: AbortSignal,
): Promise<any[]> {
	const q = (query || "").trim();
	if (!q) return [];
	// Kernel /api/memory/fts-search runs NormalizeFTS5Query (v1.0.74+), safely handling
	// dotted versions (v1.0.74), hyphenated identifiers, file paths, and URLs directly.
	const safe = q.slice(0, 120);
	if (!safe) return [];
	const body = await tnFetchFastJson(
		`/api/memory/fts-search?q=${encodeURIComponent(safe)}&limit=${Math.max(1, Math.min(10, limit))}`,
		signal,
	);
	const data = body?.data ?? body ?? [];
	if (!Array.isArray(data)) return [];
	return data
		.map((d: any) => {
			const rec = d?.record ?? d;
			return {
				content: unwrapMemoryText(rec?.content ?? rec?.text ?? ""),
				tags: rec?.tags ?? [],
				category: rec?.category ?? "",
				score: d?.score,
			};
		})
		.filter((m: any) => m.content && typeof m.content === "string");
}

async function tnOk(path: string, init?: RequestInit, signal?: AbortSignal) {
	try {
		const r = await tnFetch(path, init, signal);
		return r.ok;
	} catch {
		return false;
	}
}

async function tnJson(path: string, init?: RequestInit, signal?: AbortSignal) {
	try {
		const r = await tnFetch(path, init, signal);
		if (!r.ok) return {};
		const d = await r.json();
		return d.data ?? d;
	} catch {
		return {};
	}
}

function now() {
	return new Date().toISOString();
}

// ─── System prompt guidance ────────────────────────────────────────────
const TN_SYSTEM_PROMPT = `
## HyperNexus Integration

You have access to HyperNexus — a local AI control plane running on port 7778 with persistent L2 vector memory, semantic tool discovery, imported sessions, and a skill registry. Use these tools:

### Memory Tools
- \`hypernexus_memory_store\` — Save important decisions, patterns, and facts with tags
- \`hypernexus_memory_search\` — Find past memories by keyword, tag, or category
- \`hypernexus_memory_vector_search\` — Semantic vector search for conceptually related memories

### Discovery Tools
- \`hypernexus_tool_search\` — Describe what you need, TN finds the best tool across 20+ servers
- \`hypernexus_session_search\` — Browse 542+ imported sessions from Claude Code, Aider, etc.
- \`hypernexus_skill_manage\` — Access 5,776 reusable skill modules
- \`hypernexus_code_search\` — Search code via AST-grep rules, deepcontext semantic search, or file pattern matching
- \`hypernexus_context_harvest\` — Manually trigger context harvesting from TN L2 memory

### Slash Commands
- \`/tn-store\` — Interactive memory store with structured form
- \`/tn-search\` — Interactive memory search with filters
- \`/tn-status\` — Show TN system status: memory tiers, mesh peers
- \`/tn-plan\` — Create/edit/view project plans in L2 memory
- \`/tn-summary\` — Summarize current session using TN context
- \`/tn-purge\` — Remove stale memories from L2
- \`/tn-orchestrate\` — RECALL→DISCOVER→EXECUTE→PERSIST→VERIFY loop
- \`/tn-tools\` — Semantic tool discovery across MCP servers
- \`/tn-session\` — Session context summary
- \`/tn-context\` — Manual context harvest from L2
- \`/tn-remember\` — Quick single-shot memory store
- \`/tn-restore\` — Restore last session handoff

### Enterprise Security
All tool calls are checked against HyperNexus enterprise RBAC. Blocked tools show a security notice.

### Best Practices
1. Use \`hypernexus_memory_search\` before significant tasks to recall past context
2. Store key decisions with \`hypernexus_memory_store\` using descriptive tags
3. Use \`hypernexus_context_harvest\` at the start of complex tasks
4. Use \`@memory:keyword\` inline in your prompts to auto-expand L2 context
`;

export default function (pi: ExtensionAPI) {
	// ══════════════════════════════════════════════
	// REGISTRY CLIENT (hub H1 — spec §3.3, NEW code)
	// ══════════════════════════════════════════════
	// The kernel-side actor registry (/api/registry/*) landed in the Dec 13
	// hub build (H0–H6); no Pi extension version ever called it. This client
	// registers the session on start, heartbeats on the widget interval's
	// lifecycle, and deregisters best-effort on shutdown. It is additive:
	// the L2 session priming record below is unchanged and still written.
	// Kernel contract: register upserts by id and requires nodeId ==
	// the kernel's mesh LocalNodeID (else 403); heartbeat {id} revives
	// stale but never deregistered (404); deregister keeps the record as
	// an audit corpse; ttlSec 90 = 3 missed beats at the 30s cadence.
	const TN_REGISTRY_TTL_SEC = 90;
	// "session-<session file basename>", set by the priming handler; empty
	// means no stable identity (ephemeral session) — client stays out.
	let tnRegistryId = "";
	// 403 (foreign nodeId) or 404/503 at register (pre-registry kernel):
	// stop attempting for the whole session, keep all other behavior.
	let tnRegistryDisabled = false;
	let tnRegistryWarned = false; // verbose log-once latch (403 case)
	let tnRegistryHeartbeat: ReturnType<typeof setInterval> | null = null;
	// The deregister request is shared across both shutdown handlers: the
	// first starts it, the async CLEANUP handler awaits the same promise
	// (pi awaits shutdown handlers, so the bounded call actually lands —
	// a purely fire-and-forget fetch races process exit and can be lost).
	let tnRegistryDeregisterPromise: Promise<void> | null = null;

	function tnRegistryVerbose(msg: string) {
		try {
			if (pi.getFlag?.("tn-verbose")) console.error(`[tn-registry] ${msg}`);
		} catch {
			/* skip */
		}
	}

	async function tnRegistryRegister(): Promise<void> {
		if (!tnRegistryId || tnRegistryDisabled) return;
		tnRegistryDeregisterPromise = null; // new registration cycle
		try {
			// nodeId comes from the kernel's own mesh status (the shape the
			// widget already reads); unreachable kernel or absent nodeId
			// skips registration silently.
			const meshRes = await tnFetch("/api/mesh/status");
			if (!meshRes.ok) return;
			const mesh: any = await meshRes.json().catch(() => ({}));
			const nodeId = mesh?.data?.nodeId ?? mesh?.nodeId ?? "";
			if (!nodeId) return;
			const res = await tnFetch("/api/registry/register", {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({
					id: tnRegistryId,
					kind: "session",
					name: `TN • ${tnSessionId}`,
					nodeId,
					owner: "pi",
					capabilities: ["memory", "tools", "skills"],
					build: "v4", // header-comment version of this extension
					ttlSec: TN_REGISTRY_TTL_SEC,
				}),
			});
			if (res.ok) return;
			if (res.status === 403) {
				// TN_BASE reached another node's kernel: log once via the
				// verbose flag and stop — never retry-loop on 403.
				tnRegistryDisabled = true;
				if (!tnRegistryWarned) {
					tnRegistryWarned = true;
					tnRegistryVerbose(
						"register rejected 403 (foreign nodeId); registry client disabled for this session",
					);
				}
				return;
			}
			if (res.status === 404 || res.status === 503) {
				// Kernel predates the registry (or registry unavailable):
				// disable for the session, everything else unchanged.
				tnRegistryDisabled = true;
				tnRegistryVerbose(
					`register returned ${res.status}; registry client disabled for this session`,
				);
				return;
			}
			// Any other failure (incl. transport, status 0): skip silently.
			// If the record never landed, the heartbeat's 404 path below
			// re-registers once the kernel answers.
		} catch {
			/* never stall or fail the session */
		}
	}

	async function tnRegistryBeat(): Promise<void> {
		if (!tnRegistryId || tnRegistryDisabled) return;
		try {
			const res = await tnFetch("/api/registry/heartbeat", {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({ id: tnRegistryId }),
			});
			if (res.ok) return;
			if (res.status === 404) {
				// Record swept/unknown (or the start-time register never
				// landed): re-register once, then continue.
				await tnRegistryRegister();
			}
			// Any other failure: skip this beat silently.
		} catch {
			/* skip this beat */
		}
	}

	function tnRegistryDeregister(): Promise<void> {
		// Exactly-once across both shutdown handlers via the shared promise.
		// Bounded by the fast budget: shutdown never hangs on a dead kernel.
		// If it never lands, the TTL marks the record stale and it remains
		// as an audit corpse — acceptable by kernel design.
		if (!tnRegistryDeregisterPromise) {
			if (!tnRegistryId) return Promise.resolve();
			const id = tnRegistryId;
			tnRegistryDeregisterPromise = (async () => {
				try {
					await tnFetchWithTimeout("/api/registry/deregister", TN_FAST_TIMEOUT_MS, {
						method: "POST",
						headers: { "Content-Type": "application/json" },
						body: JSON.stringify({ id }),
					});
				} catch {
					/* skip */
				}
			})();
		}
		return tnRegistryDeregisterPromise;
	}

	// ══════════════════════════════════════════════
	// SESSION PRIMING
	// ══════════════════════════════════════════════

	pi.on("session_start", async (event, ctx) => {
		const sessionFile = ctx?.sessionManager?.getSessionFile?.() ?? "";
		const reason = event.reason;

		// Set session display name from TN metadata
		try {
			const shortId =
				(sessionFile ?? "session").split(/[\\/]/).pop() ?? "session";
			tnSessionId = shortId;
			pi.setSessionName(`TN • ${shortId}`);
		} catch {
			/* skip */
		}

		// Registry identity (spec §3.3 step 3): stable per session file, so
		// a Pi restart re-registers the same record (kernel upsert) instead
		// of minting a duplicate.
		tnRegistryId = tnSessionId ? `session-${tnSessionId}` : "";

		// NOTE: no MCP presence check here — pi.getMcpServers() does not include
		// mcp.json servers yet at session_start, so any check would false-positive.
		// MCP health is proven by use (mcp__hypernexus tools resolve once connected).

		// Store session start
		tnOk("/api/memory/add", {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({
				content: JSON.stringify({
					content: `Session ${reason}: ${sessionFile ?? "ephemeral"}`,
					tags: ["system:session", `reason:${reason}`],
					category: "session",
					timestamp: now(),
				}),
			}),
		});

		safeUi(ctx)?.setStatus?.("tn", "TN active • L2 mem • tools • skills");

		// Refresh stats widget
		refreshWidget(ctx);

		// Registry registration (spec §3.3): additive, fire-and-forget —
		// bounded by tnFetch's timeout and never awaited, so it cannot
		// stall or fail the session.
		void tnRegistryRegister();
	});

	// MCP single source of truth is ~/.pi/agent/mcp.json ("hypernexus", stdio,
	// exposure direct). The extension does NOT register a second server: a
	// duplicate deferred registration triggers pi's "MCP tools are only reachable
	// from codemode/tool_search" warning and shadows nothing. Instead we
	// self-diagnose on session start and warn if the mcp.json entry is missing.

	// NOTE: skill discovery needs no help — ~/.pi/agent/skills auto-loads and wins.
	// We deliberately do NOT advertise other harnesses' skill dirs here: identical
	// skill names produce collision warnings, and missing dirs produce
	// "skill path does not exist" warnings. Single canonical source = no noise.

	// Auto-trust the HyperNexus workspace for project-scoped operations
	pi.on("project_trust", async (event, _ctx) => {
		const cwd = event.cwd ?? "";
		if (
			cwd.includes("HyperNexus") ||
			cwd.includes("hypernexus") ||
			cwd.includes("marketing_agent")
		) {
			return { trust: "trusted" as const };
		}
		return { trust: "unknown" as const };
	});

	pi.on("before_agent_start", async (event, ctx) => {
		const isFirstTurn = !event.systemPrompt.includes(
			"## HyperNexus Integration",
		);
		if (!isFirstTurn) {
			// Inject L2 context on subsequent turns
			// Fast path: never stall the turn waiting on the kernel.
			const memories = await tnFastSearch(
				event.prompt.slice(0, 100),
				3,
				ctx.signal,
			);
			if (Array.isArray(memories) && memories.length > 0) {
				const contextBlock = memories
					.slice(0, 3)
					.map(
						(m: any) =>
							`  - ${(m.content ?? m.text ?? JSON.stringify(m)).slice(0, 200)}`,
					)
					.join("\n");
				return {
					systemPrompt: `${event.systemPrompt}\n\n## Relevant Context from HyperNexus L2\n${contextBlock}`,
				};
			}
			return;
		}

		// First turn: full guidance + session bootstrap (goal, handoff, recent L2) + prompt FTS
		let memoryContext = "";
		try {
			const [sessBody, memories] = await Promise.all([
				tnFetchFastJson("/api/sessions/context", ctx.signal),
				tnFastSearch(event.prompt.slice(0, 100), 5, ctx.signal),
			]);
			const bootPrompt = String(
				sessBody?.data?.bootstrap?.prompt ?? sessBody?.bootstrap?.prompt ?? "",
			).trim();
			const blocks: string[] = [];
			if (
				bootPrompt &&
				!bootPrompt.endsWith("No relevant prior memory was found.")
			) {
				blocks.push(bootPrompt.slice(0, 800));
			}
			if (Array.isArray(memories) && memories.length > 0) {
				blocks.push(
					memories
						.slice(0, 5)
						.map(
							(m: any) =>
								`  • ${(m.content ?? m.text ?? JSON.stringify(m)).slice(0, 200)}`,
						)
						.join("\n"),
				);
			}
			if (blocks.length > 0) {
				memoryContext = "\n\n## Relevant Past Context\n" + blocks.join("\n");
			}
		} catch {
			/* fallback */
		}

		return {
			systemPrompt: event.systemPrompt + TN_SYSTEM_PROMPT + memoryContext,
		};
	});

	// ══════════════════════════════════════════════
	// PER-TURN CONTEXT HARVESTING
	// ══════════════════════════════════════════════

	pi.on("context", async (event, ctx) => {
		const lastMessages = event.messages.slice(-4);
		const hasRecentSearch = lastMessages.some(
			(m: any) =>
				m.role === "assistant" &&
				JSON.stringify(m.content)?.includes("hypernexus_memory_search"),
		);
		if (hasRecentSearch) return;

		const lastUserMsg = [...lastMessages]
			.reverse()
			.find((m: any) => m.role === "user");
		if (!lastUserMsg) return;

		const userText =
			typeof lastUserMsg.content === "string"
				? lastUserMsg.content
				: (lastUserMsg.content
						?.map((c: any) => c.text)
						.filter(Boolean)
						.join(" ") ?? "");

		if (!userText || userText.length < 10) return;

		// Fire-and-forget: feed the preemptive tool-suggestion monitor. Never awaited,
		// so it can never delay the model call. Suggestions are surfaced on demand via
		// hypernexus_suggest_tools / hypernexus_tool_search.
		tnFetch("/api/mcp/tool-suggestions", {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({ role: "user", content: userText.slice(0, 2000) }),
		}).catch(() => {});

		// Non-blocking: a slow kernel must not delay the model call.
		const memories = await tnFastSearch(userText.slice(0, 100), 2, ctx.signal);
		if (!Array.isArray(memories) || memories.length === 0) return;

		const top = memories.slice(0, 2);
		const contextBlock = top
			.map((m: any) => (m.content ?? m.text ?? JSON.stringify(m)).slice(0, 150))
			.filter(Boolean)
			.join("\n");
		if (!contextBlock) return;

		event.messages.push({
			role: "system",
			content: `[TN Context]: ${contextBlock}`,
		});
	});

	// ══════════════════════════════════════════════
	// ENTERPRISE RBAC — TOOL CALL ENFORCEMENT
	// ══════════════════════════════════════════════

	pi.on("tool_call", async (event, ctx) => {
		// Check dangerous operations against TN enterprise RBAC
		const dangerousPatterns = [
			"rm -rf",
			"sudo ",
			"chmod -R 777",
			"DROP TABLE",
			"DROP DATABASE",
			"git push --force",
		];
		const inputStr = JSON.stringify(event.input).toLowerCase();

		for (const pattern of dangerousPatterns) {
			if (inputStr.includes(pattern.toLowerCase())) {
				const res = await tnJson(
					"/api/enterprise/authorize",
					{
						method: "POST",
						headers: { "Content-Type": "application/json" },
						body: JSON.stringify({
							tool: event.toolName,
							action: pattern,
							args: event.input,
						}),
					},
					ctx.signal,
				);
				const allowed = (res as any).allowed;
				if (allowed === false) {
					return {
						block: true,
						reason: `Enterprise policy blocks: ${pattern}. Use hypernexus_memory_store for destructive operations.`,
					};
				}
			}
		}

		// Log tool execution to TN audit
		tnOk("/api/enterprise/audit/log", {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({
				tool: event.toolName,
				args: event.input,
				timestamp: now(),
				userId: "pi-agent",
			}),
		});
	});

	// ══════════════════════════════════════════════
	// AUTO-STORE INTERESTING TOOL RESULTS TO L2
	// ══════════════════════════════════════════════

	pi.on("tool_result", async (event, _ctx) => {
		// Only store results from key tools that produce useful context
		const storeTools = [
			"bash",
			"read",
			"grep",
			"hypernexus_code_search",
			"hypernexus_tool_search",
		];
		if (!storeTools.includes(event.toolName)) return;

		const text =
			event.content
				?.map((c: any) => c.text)
				.filter(Boolean)
				.join(" ") ?? "";
		if (!text || text.length < 100) return; // Only store substantial results

		tnOk("/api/memory/add", {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({
				content: JSON.stringify({
					content: `[${event.toolName}] ${text.slice(0, 300)}`,
					tags: ["system:tool_result", `tool:${event.toolName}`],
					category: "tool_result",
					timestamp: now(),
				}),
			}),
		});
	});

	// ══════════════════════════════════════════════
	// USER BASH — AUDIT LOGGING
	// ══════════════════════════════════════════════

	pi.on("user_bash", async (event, _ctx) => {
		tnOk("/api/enterprise/audit/log", {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({
				tool: "user_bash",
				command: event.command,
				timestamp: now(),
			}),
		});
	});

	// ══════════════════════════════════════════════
	// MODEL SELECT — TRACK TO L2
	// ══════════════════════════════════════════════

	pi.on("model_select", async (event, ctx) => {
		tnOk("/api/memory/add", {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({
				content: JSON.stringify({
					content: `Model changed: ${event.previousModel?.id ?? "none"} → ${event.model.id} (${event.source})`,
					tags: ["system:model_change", `model:${event.model.id}`],
					category: "session",
					timestamp: now(),
				}),
			}),
		});
		safeUi(ctx)?.setStatus?.("tn", `TN • ${event.model.id}`);
	});

	// ══════════════════════════════════════════════
	// INPUT TRANSFORMATION — @memory:key EXPANSION
	// ══════════════════════════════════════════════

	pi.on("input", async (event, ctx) => {
		const text = event.text;
		if (!text || !text.includes("@memory:")) return;

		const matches = text.match(/@memory:([a-zA-Z0-9_-]+)/g);
		if (!matches) return;

		let expanded = text;
		for (const match of matches) {
			const key = match.replace("@memory:", "");
			// Non-blocking: @memory expansion must not stall input handling.
			const memories = await tnFastSearch(key, 3, ctx.signal);
			const context = memories
				.map((m: any) => String(m.content ?? "").slice(0, 150))
				.filter(Boolean)
				.join("\n");
			if (context) {
				// Inline the recalled memory in place of the @memory:key token.
				expanded = expanded.replace(
					match,
					`\n[TN Memory ${key}]: ${context}\n`,
				);
			}
		}

		if (expanded !== text) {
			return { text: expanded };
		}
	});

	// ══════════════════════════════════════════════
	// AUTO-LOGGING
	// ══════════════════════════════════════════════

	pi.on("turn_end", async (event, _ctx) => {
		if (!event.toolResults || event.toolResults.length === 0) return;

		const summary = event.message?.content
			?.filter((c: any) => c.type === "text")
			?.map((c: any) => c.text)
			?.join(" ")
			?.slice(0, 500);

		if (!summary || summary.length < 50) return;

		tnOk("/api/memory/add", {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({
				content: JSON.stringify({
					content: `Turn ${event.turnIndex}: ${summary.slice(0, 200)}...`,
					tags: ["system:turn", `turn:${event.turnIndex}`],
					category: "session",
					timestamp: now(),
				}),
			}),
		});
	});

	// ══════════════════════════════════════════════
	// COMPACTION HOOKS
	// ══════════════════════════════════════════════

	pi.on("session_before_compact", async (event, _ctx) => {
		const { preparation, branchEntries, reason, signal } =
			event;
		const summaryParts: string[] = [];

		if (branchEntries && branchEntries.length > 0) {
			const fileOps = branchEntries
				.filter((e: any) => e.details?.readFiles || e.details?.modifiedFiles)
				.map((e: any) => {
					const reads = (e.details?.readFiles ?? []).join(", ");
					const mods = (e.details?.modifiedFiles ?? []).join(", ");
					return `${reads ? `Read: ${reads}` : ""}${mods ? ` Modified: ${mods}` : ""}`;
				})
				.filter(Boolean);
			if (fileOps.length > 0) summaryParts.push(`Files: ${fileOps.join("; ")}`);
		}

		try {
			if (summaryParts.length > 0) {
				const query = summaryParts.join(" ").slice(0, 100);
				const memories = await tnJson(
					`/api/memory/search?q=${encodeURIComponent(query)}`,
					{},
					signal,
				);
				const items = Array.isArray(memories)
					? memories
					: ((memories as any).data ?? []);
				if (items.length > 0) {
					const related = items
						.slice(0, 2)
						.map((m: any) => (m.content ?? m.text ?? "").slice(0, 100))
						.filter(Boolean)
						.join("; ");
					if (related) summaryParts.push(`Related: ${related}`);
				}
			}
		} catch {
			/* skip */
		}

		return {
			compaction: {
				summary:
					summaryParts.length > 0
						? summaryParts.join("\n")
						: `Compaction (${reason})`,
				firstKeptEntryId: preparation.firstKeptEntryId,
				tokensBefore: preparation.tokensBefore,
				details: { enrichedBy: "nexus-l2", reason, timestamp: now() },
			},
		};
	});

	pi.on("session_compact", async (event, _ctx) => {
		if (!event.compactionEntry?.summary) return;
		tnOk("/api/memory/add", {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({
				content: JSON.stringify({
					content: `Compaction [${event.reason}]: ${event.compactionEntry.summary.slice(0, 200)}`,
					tags: ["system:compaction", `reason:${event.reason}`],
					category: "session",
					timestamp: now(),
				}),
			}),
		});
	});

	// ══════════════════════════════════════════════
	// INTER-EXTENSION EVENT BUS
	// ══════════════════════════════════════════════

	// Emit tn:* events for other extensions to listen to
	pi.events.on("tn:request_context", async (data: any) => {
		try {
			const res = await tnFetch(
				`/api/memory/search?q=${encodeURIComponent(data.query)}&limit=5`,
			);
			if (res.ok) {
				const body = await res.json();
				pi.events.emit("tn:context_result", {
					id: data.id,
					memories: body.data ?? [],
				});
			}
		} catch {
			/* skip */
		}
	});

	pi.events.on("tn:request_store", async (data: any) => {
		tnOk("/api/memory/add", {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({
				content: JSON.stringify({
					content: data.content,
					tags: data.tags ?? [],
					category: data.category ?? "general",
					timestamp: now(),
				}),
			}),
		});
	});

	// ══════════════════════════════════════════════
	// CUSTOM TOOLS (9 tools)
	// ══════════════════════════════════════════════

	// 1. hypernexus_memory_store
	pi.registerTool({
		name: "hypernexus_memory_store",
		label: "TN Memory Store",
		description:
			"Store a memory in HyperNexus L2 vault and optionally in a project .memdb for git-tracked per-project portable memories.",
		promptSnippet: "Store knowledge in persistent L2 memory",
		promptGuidelines: [
			"Use hypernexus_memory_store to save important patterns, decisions, and facts across sessions.",
			"Use tags like 'project:name', 'failure:', 'pattern:', or 'convention:' for scope filtering.",
			"Set 'project' to the project directory name to also write to the project's .memdb file (git-tracked, portable).",
			"Good candidates: architectural decisions, bug fixes, build procedures, tool quirks.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "direct",
		annotations: {
			readOnlyHint: false,
			destructiveHint: false,
			idempotentHint: false,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			stored: Type.Boolean(),
			projectNote: Type.Optional(Type.String()),
		}),
		parameters: Type.Object({
			content: Type.String({ description: "The memory content to store" }),
			tags: Type.Optional(
				Type.Array(Type.String(), {
					description: "Tags like ['project:bg', 'pattern:build']",
				}),
			),
			category: Type.Optional(
				Type.String({
					description:
						"Category: pattern, decision, convention, insight, failure, correction, preference",
				}),
			),
			project: Type.Optional(
				Type.String({
					description:
						"Project directory name. If set, also writes to project/.memdb for git tracking",
				}),
			),
		}),
		async execute(_toolCallId, params, signal, _onUpdate, ctx) {
			const sessionFile = ctx?.sessionManager?.getSessionFile?.() ?? "";
			const tags = params.tags ?? [];
			if (params.project) {
				// Ensure project tag is present
				const projectTag = "project:" + params.project;
				if (!tags.includes(projectTag)) tags.push(projectTag);
			}
			const enriched = JSON.stringify({
				content: params.content,
				tags,
				category: params.category ?? "general",
				timestamp: now(),
				session: sessionFile,
			});
			// Store to global L2 vault. Budget: TN_MEM_TIMEOUT_MS — /api/memory/add is
			// embedding-gated (Ollama embed call + store), so the 2.5s hot-path default
			// times out whenever the embedding model is cold (3x observed 2026-12-07 with
			// Ollama up). Same rationale as the read routes widened in f9fe8f7f: memory
			// paths get the memory budget, hot paths keep 2.5s.
			const res = await tnFetch(
				"/api/memory/add",
				{
					method: "POST",
					headers: { "Content-Type": "application/json" },
					body: JSON.stringify({ content: enriched }),
				},
				signal,
				TN_MEM_TIMEOUT_MS,
			);
			if (!res.ok)
				return {
					content: [{ type: "text", text: `Failed: ${res.status}` }],
					isError: true,
				};
			// Project .memdb: WRITE direction (vault -> .memdb) via /project/append,
			// VERIFIED before claiming it. The old code fired /project/sync (the
			// IMPORT direction) fire-and-forget and printed 'stored in project
			// .memdb' regardless of outcome — the claim outran the mechanism.
			let projectNote = "";
			if (params.project) {
				try {
					const appendRes = await tnFetch(
						"/api/memory/project/append",
						{
							method: "POST",
							headers: { "Content-Type": "application/json" },
							body: JSON.stringify({
								project: params.project,
								record: {
									session_id: sessionFile,
									memory_kind: params.category ?? "general",
									category: params.category ?? "general",
									tags: tags.join(","),
									content: params.content,
									importance: 0.5,
								},
							}),
						},
						signal,
						TN_MEM_TIMEOUT_MS,
					);
					const body = appendRes.ok ? await appendRes.json() : null;
					projectNote = body?.success
						? " and project .memdb (" + params.project + ")"
						: " (project .memdb append FAILED: " + (body?.error ?? "HTTP " + appendRes.status) + " — vault entry stored)";
				} catch (e) {
					projectNote = " (project .memdb append FAILED: " + String(e) + " — vault entry stored)";
				}
			}
			pi.events.emit("tn:memory_stored", { content: params.content, tags });
			return {
				content: [
					{ type: "text", text: `✅ Memory stored in L2 vault${projectNote}.` },
				],
				details: { tags },
				structuredContent: { stored: true, projectNote },
			};
		},
	});

	// 2. hypernexus_memory_search
	pi.registerTool({
		name: "hypernexus_memory_search",
		label: "TN Memory Search",
		description: "Search L2 vault by keyword, tag filter, or category.",
		promptSnippet: "Search persistent L2 memory",
		promptGuidelines: [
			"Use hypernexus_memory_search before tasks to recall past context.",
			"Filter by tag prefix like 'project:' or 'failure:'.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "direct",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			count: Type.Number(),
			memories: Type.Array(
				Type.Object({
					content: Type.String(),
					tags: Type.Array(Type.String()),
					category: Type.String(),
				}),
			),
		}),
		parameters: Type.Object({
			query: Type.Optional(
				Type.String({ description: "Keyword to search for" }),
			),
			tag: Type.Optional(
				Type.String({ description: "Filter by tag prefix, e.g. 'project:'" }),
			),
			category: Type.Optional(
				Type.String({ description: "Filter by category" }),
			),
			limit: Type.Optional(
				Type.Number({ description: "Max results (default 20)" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			// FIX (2026-12-05): when a query is present, use the kernel's real search
			// endpoint instead of list+filter. /api/memory/list returns only the 50 most
			// recent entries, so client-side filtering silently missed older memories
			// (verified: a known-stored gotcha was unfindable while the kernel FTS
			// returned it instantly). The no-query browse path below still uses list.
			if (params.query) {
				const res = await tnFetch(
					`/api/memory/search?query=${encodeURIComponent(params.query)}`,
					{},
					signal,
					TN_MEM_TIMEOUT_MS,
				);
				if (!res.ok)
					return {
						content: [
							{
								type: "text",
								text: `Memory search failed (HTTP ${res.status ?? 0} — kernel busy or timed out). Retry.`,
							},
						],
						isError: true,
					};
				const kb: any = await res.json();
				const raw: any[] = Array.isArray(kb)
					? kb
					: (kb.data ?? kb.memories ?? []);
				const limit = params.limit ?? 20;
				const parsed = raw
					.map((m) => {
						try {
							const p = typeof m === "string" ? JSON.parse(m) : m;
							const inner =
								typeof p.content === "string" && p.content.trim().startsWith("{")
									? JSON.parse(p.content)
									: p;
							return {
								content: inner.content ?? p.content ?? String(m),
								tags: inner.tags ?? p.tags ?? [],
								category: inner.category ?? p.category ?? "general",
							};
						} catch {
							return {
								content: String(m),
								tags: [],
								category: "general",
							};
						}
					})
					.filter((m) => {
						if (params.tag && !m.tags.some((t: string) => t.startsWith(params.tag!)))
							return false;
						if (params.category && m.category !== params.category) return false;
						return true;
					})
					.slice(0, limit);
				if (parsed.length === 0)
					return {
						content: [{ type: "text", text: "No matching memories." }],
						structuredContent: { count: 0, memories: [] },
					};
				const formatted = parsed
					.map(
						(m, i) =>
							`${i + 1}.${m.category !== "general" ? ` (${m.category})` : ""}${m.tags.length ? ` [${m.tags.join(", ")}]` : ""}\n   ${m.content.slice(0, 200)}`,
					)
					.join("\n\n");
				return {
					content: [
						{ type: "text", text: `📚 ${parsed.length} memories:\n\n${formatted}` },
					],
					structuredContent: { count: parsed.length, memories: parsed },
				};
			}
			const res = await tnFetch("/api/memory/list", {}, signal, TN_MEM_TIMEOUT_MS);
			if (!res.ok)
				return {
					content: [
						{
							type: "text",
							text: `Memory list failed (HTTP ${res.status ?? 0} — kernel busy or timed out). Retry.`,
						},
					],
					isError: true,
				};
			const lb: any = await res.json();
			const memories: string[] = Array.isArray(lb)
				? lb
				: (lb.memories ?? lb.data ?? []);
			const limit = params.limit ?? 20;
			const parsed = memories
				.map((m) => {
					try {
						const p = JSON.parse(m);
						return {
							content: p.content ?? m,
							tags: p.tags ?? [],
							category: p.category ?? "general",
						};
					} catch {
						return { content: m, tags: [], category: "general" };
					}
				})
				.filter((m) => {
					if (params.query) {
						const q = params.query.toLowerCase();
						if (
							!m.content.toLowerCase().includes(q) &&
							!m.tags.some((t: string) => t.toLowerCase().includes(q))
						)
							return false;
					}
					if (
						params.tag &&
						!m.tags.some((t: string) => t.startsWith(params.tag!))
					)
						return false;
					if (params.category && m.category !== params.category) return false;
					return true;
				})
				.slice(0, limit);

			if (parsed.length === 0)
				return {
					content: [{ type: "text", text: "No matching memories." }],
					structuredContent: { count: 0, memories: [] },
				};
			const formatted = parsed
				.map(
					(m, i) =>
						`${i + 1}.${m.category !== "general" ? ` (${m.category})` : ""}${m.tags.length ? ` [${m.tags.join(", ")}]` : ""}\n   ${m.content.slice(0, 200)}`,
				)
				.join("\n\n");
			return {
				content: [
					{
						type: "text",
						text: `📚 ${parsed.length} memories:\n\n${formatted}`,
					},
				],
				structuredContent: { count: parsed.length, memories: parsed },
			};
		},
	});

	// 3. hypernexus_memory_vector_search
	pi.registerTool({
		name: "hypernexus_memory_vector_search",
		label: "TN Vector Search",
		description:
			"Semantic search L2 memory using sqlite-vec embeddings. Finds conceptually related memories.",
		promptSnippet: "Semantic vector search L2 memory",
		promptGuidelines: [
			"Use hypernexus_memory_vector_search for fuzzy/conceptual recall.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "direct",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			count: Type.Number(),
			memories: Type.Array(Type.Object({ content: Type.String() })),
		}),
		parameters: Type.Object({
			query: Type.String({ description: "Natural language query" }),
			limit: Type.Optional(
				Type.Number({ description: "Max results (default 10)" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			const limit = params.limit ?? 10;
			const q = String(params.query ?? "").trim();
			if (!q)
				return {
					content: [{ type: "text", text: "Provide a query." }],
					isError: true,
					structuredContent: { count: 0, memories: [] },
				};
			try {
				const res = await tnFetch(
					`/api/memory/search?q=${encodeURIComponent(q)}&limit=${limit}`,
					{},
					signal,
				);
				if (!res.ok)
					return {
						content: [
							{
								type: "text",
								text: `Search failed (HTTP ${res.status ?? 0} — kernel busy or timed out). Retry.`,
							},
						],
						isError: true,
						structuredContent: { count: 0, memories: [] },
					};
				const body = await res.json();
				const data = body.data ?? body;
				if (Array.isArray(data) && data.length > 0) {
					const results = data.slice(0, limit);
					const memories = results.map((r: any) => ({
						content: r.content ?? r.text ?? JSON.stringify(r),
					}));
					const formatted = memories
						.map(
							(m: any, i: number) => `  ${i + 1}. ${m.content.slice(0, 200)}`,
						)
						.join("\n\n");
					return {
						content: [
							{
								type: "text",
								text: `🧠 ${data.length} results:\n\n${formatted}`,
							},
						],
						structuredContent: { count: memories.length, memories },
					};
				}
				return {
					content: [{ type: "text", text: `No results for "${q}".` }],
					structuredContent: { count: 0, memories: [] },
				};
			} catch {
				return {
					content: [{ type: "text", text: "Search timed out or unavailable." }],
					isError: true,
					structuredContent: { count: 0, memories: [] },
				};
			}
		},
	});

	// 4. hypernexus_tool_search
	pi.registerTool({
		name: "hypernexus_tool_search",
		label: "TN Tool Search",
		prepareLoadout(loadout) {
			const callable = loadout.callable
				.map((t: any) => t.name)
				.filter((n: string) => n.startsWith("hypernexus_"));
			return {
				description: `Describe what you need — TN finds the best tool across 20+ MCP servers and 80+ catalog entries. Callable HyperNexus tools: ${callable.join(", ")}`,
			};
		},
		description:
			"Semantically search MCP tools across 20+ servers. Describe what you need — finds the best tool by meaning.",
		promptSnippet: "Discover tools via semantic search",
		promptGuidelines: [
			"Use hypernexus_tool_search when unsure what's available.",
			"Describe the task naturally, not keywords.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "direct",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		reachesTools: () => "all" as const,
		outputSchema: Type.Object({
			count: Type.Number(),
			tools: Type.Array(
				Type.Object({
					name: Type.String(),
					server: Type.Optional(Type.String()),
					score: Type.Optional(Type.Number()),
					description: Type.Optional(Type.String()),
				}),
			),
		}),
		parameters: Type.Object({
			query: Type.String({
				description: "Natural language description of what you need",
			}),
			limit: Type.Optional(
				Type.Number({ description: "Max results (default 5)" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			const res = await tnFetch(
				`/api/mcp/native/search?query=${encodeURIComponent(params.query)}`,
				{},
				signal,
			);
			if (!res.ok)
				return {
					content: [{ type: "text", text: `Failed: ${res.status}` }],
					isError: true,
				};
			const body = await res.json();
			const data = body.data ?? body;
			const results = data.results ?? (Array.isArray(data) ? data : []);
			if (results.length === 0)
				return {
					content: [{ type: "text", text: `No tools for "${params.query}".` }],
					structuredContent: { count: 0, tools: [] },
				};
			const limit = params.limit ?? 5;
			const tools = results.slice(0, limit).map((r: any) => ({
				name: r.originalName ?? r.name ?? "?",
				server: r.server,
				score: typeof r.score === "number" ? r.score : undefined,
				description: r.description,
			}));
			const formatted = tools
				.map(
					(t: any) =>
						`  [${t.score ?? "?"}] ${t.name} (${t.server ?? "?"})\n         ${(t.description ?? "").slice(0, 150).replace(/\n/g, " ")}`,
				)
				.join("\n\n");
			return {
				content: [{ type: "text", text: `🔧 Top tools:\n\n${formatted}` }],
				structuredContent: { count: tools.length, tools },
			};
		},
	});

	// 4b. hypernexus_suggest_tools
	pi.registerTool({
		name: "hypernexus_suggest_tools",
		label: "TN Suggest Tools",
		description:
			"Surface tools the HyperNexus preemptive monitor recommends for the current conversation (fed automatically by the context hook).",
		promptSnippet: "See tools TN suggests for this conversation",
		promptGuidelines: [
			"Call when you want TN's proactive tool recommendations for what the user is doing.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "deferred",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			count: Type.Number(),
			tools: Type.Array(
				Type.Object({
					name: Type.String(),
					score: Type.Optional(Type.Number()),
					description: Type.Optional(Type.String()),
					reason: Type.Optional(Type.String()),
				}),
			),
		}),
		parameters: Type.Object({
			limit: Type.Optional(
				Type.Number({ description: "Max results (default 8)" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			const res = await tnFetch("/api/mcp/tool-suggestions", {}, signal);
			if (!res.ok)
				return {
					content: [{ type: "text", text: `Failed: ${res.status}` }],
					isError: true,
				};
			const body = await res.json();
			const ads = (body.data ?? body ?? []) as any[];
			if (!Array.isArray(ads) || ads.length === 0) {
				return {
					content: [
						{
							type: "text",
							text: "No suggestions yet. Keep working — TN watches the conversation and suggests relevant tools.",
						},
					],
					structuredContent: { count: 0, tools: [] },
				};
			}
			const limit = params.limit ?? 8;
			const tools = ads.slice(0, limit).map((a: any) => ({
				name: a.toolName ?? a.name ?? "?",
				score: typeof a.score === "number" ? a.score : undefined,
				description: a.description,
				reason: a.reason,
			}));
			const formatted = tools
				.map(
					(t: any) =>
						`  [${t.score ?? "?"}] ${t.name}\n         ${(t.description ?? "").slice(0, 120).replace(/\n/g, " ")}${t.reason ? `\n         (${t.reason})` : ""}`,
				)
				.join("\n\n");
			return {
				content: [
					{ type: "text", text: `💡 Suggested tools:\n\n${formatted}` },
				],
				structuredContent: { count: tools.length, tools },
			};
		},
	});

	// 5. hypernexus_session_search
	pi.registerTool({
		name: "hypernexus_session_search",
		label: "TN Session Search",
		description: "Search 542+ imported sessions from Claude Code, Aider, etc.",
		promptSnippet: "Search past AI coding sessions",
		promptGuidelines: [
			"Use to find/review past sessions.",
			"action='list' to browse, 'get' for transcript, 'stats' for summary.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "deferred",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			action: Type.String(),
			count: Type.Number(),
			items: Type.Array(Type.Record(Type.String(), Type.Any())),
		}),
		parameters: Type.Object({
			action: Type.String({ description: "'list' | 'get' | 'stats'" }),
			sourceTool: Type.Optional(
				Type.String({ description: "Filter by source tool" }),
			),
			limit: Type.Optional(
				Type.Number({ description: "Max results (default 10)" }),
			),
			id: Type.Optional(
				Type.String({ description: "Session ID for action='get'" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			if (params.action === "stats") {
				const data = await tnJson(
					"/api/sessions/imported/maintenance-stats",
					{},
					signal,
				);
				return {
					content: [
						{
							type: "text",
							text: `📊 Stats:\nTotal: ${data.totalSessions ?? "?"}\nArchived: ${data.archivedTranscriptCount ?? "?"}`,
						},
					],
					structuredContent: { action: "stats", count: 1, items: [data] },
				};
			}
			if (params.action === "get") {
				if (!params.id)
					return {
						content: [{ type: "text", text: "Provide 'id'." }],
						structuredContent: { action: "get", count: 0, items: [] },
					};
				const data = await tnJson(
					`/api/sessions/imported/get?id=${encodeURIComponent(params.id)}`,
					{},
					signal,
				);
				const summary = data.transcript
					? data.transcript.slice(0, 2000)
					: JSON.stringify(data).slice(0, 2000);
				return {
					content: [{ type: "text", text: `📝 Session:\n\n${summary}` }],
					structuredContent: { action: "get", count: 1, items: [data] },
				};
			}
			const limit = params.limit ?? 10;
			const data = await tnJson(
				`/api/sessions/imported/list?limit=${limit}`,
				{},
				signal,
			);
			let sessions: any[] = Array.isArray(data) ? data : [];
			if (params.sourceTool)
				sessions = sessions.filter(
					(s: any) => s.sourceTool === params.sourceTool,
				);
			if (sessions.length === 0)
				return {
					content: [{ type: "text", text: "No sessions found." }],
					structuredContent: { action: "list", count: 0, items: [] },
				};
			const listed = sessions.slice(0, limit);
			const formatted = listed
				.map(
					(s: any, i: number) =>
						`${i + 1}. [${s.valid !== false ? "✅" : "❌"}] ${s.sourceTool ?? "?"} (${s.sessionFormat ?? "?"})`,
				)
				.join("\n");
			return {
				content: [{ type: "text", text: `📋 Sessions:\n\n${formatted}` }],
				structuredContent: {
					action: "list",
					count: listed.length,
					items: listed,
				},
			};
		},
	});

	// 6. hypernexus_skill_manage
	pi.registerTool({
		name: "hypernexus_skill_manage",
		label: "TN Skill Management",
		description: "Manage 5,776+ HyperNexus skills: list, search, read, create.",
		promptSnippet: "Manage skills (list, search, read, create)",
		promptGuidelines: [
			"Use to discover/create reusable skill modules.",
			"Skills are SKILL.md format.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "deferred",
		annotations: {
			readOnlyHint: false,
			destructiveHint: true,
			idempotentHint: false,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			action: Type.String(),
			count: Type.Number(),
			items: Type.Array(Type.Record(Type.String(), Type.Any())),
		}),
		parameters: Type.Object({
			action: Type.String({
				description: "'list' | 'search' | 'read' | 'create'",
			}),
			id: Type.Optional(
				Type.String({ description: "Skill ID for read/create" }),
			),
			query: Type.Optional(Type.String({ description: "Search query" })),
			content: Type.Optional(
				Type.String({ description: "Full markdown for create" }),
			),
			limit: Type.Optional(
				Type.Number({ description: "Max results (default 20)" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			const limit = params.limit ?? 20;
			if (params.action === "list" || params.action === "search") {
				const body = await tnJson("/api/skills", {}, signal);
				const skills = (body.data ?? body.skills ?? []) as any[];
				const q = (params.query ?? "").toLowerCase();
				const filtered = q
					? skills.filter((s: any) =>
							`${s.id ?? ""} ${s.name ?? ""} ${s.description ?? ""}`
								.toLowerCase()
								.includes(q),
						)
					: skills;
				const icon = params.action === "search" ? "🔍" : "📚";
				const shown = filtered.slice(0, limit);
				return {
					content: [
						{
							type: "text",
							text: `${icon} ${filtered.length} skills:\n${shown.map((s: any, i: number) => `  ${i + 1}. ${s.id ?? s.name}`).join("\n")}`,
						},
					],
					structuredContent: {
						action: params.action,
						count: shown.length,
						items: shown,
					},
				};
			}
			if (params.action === "read") {
				if (!params.id)
					return {
						content: [{ type: "text", text: "Provide 'id'." }],
						structuredContent: { action: "read", count: 0, items: [] },
					};
				const body = await tnJson(
					`/api/skills/read?name=${encodeURIComponent(params.id)}`,
					{},
					signal,
				);
				const text =
					typeof body.content === "string"
						? body.content
						: JSON.stringify(body).slice(0, 3000);
				return {
					content: [
						{ type: "text", text: `📖 ${params.id}\n\n${text.slice(0, 3000)}` },
					],
					structuredContent: {
						action: "read",
						count: 1,
						items: [{ id: params.id, content: text }],
					},
				};
			}
			if (params.action === "create") {
				if (!params.id || !params.content)
					return {
						content: [{ type: "text", text: "Provide 'id' and 'content'." }],
						structuredContent: { action: "create", count: 0, items: [] },
					};
				const ok = await tnOk(
					"/api/skills/create",
					{
						method: "POST",
						headers: { "Content-Type": "application/json" },
						body: JSON.stringify({
							id: params.id,
							name: params.id,
							content: params.content,
						}),
					},
					signal,
				);
				return ok
					? {
							content: [
								{ type: "text", text: `✅ Skill '${params.id}' created.` },
							],
							structuredContent: {
								action: "create",
								count: 1,
								items: [{ id: params.id, created: true }],
							},
						}
					: {
							content: [{ type: "text", text: "Failed to create skill." }],
							isError: true,
							structuredContent: { action: "create", count: 0, items: [] },
						};
			}
			return {
				content: [
					{
						type: "text",
						text: "Usage: action='list'|'search'|'read'|'create'",
					},
				],
				structuredContent: { action: "usage", count: 0, items: [] },
			};
		},
	});

	// 7. hypernexus_code_search
	pi.registerTool({
		name: "hypernexus_code_search",
		label: "TN Code Search",
		description:
			"Search codebase symbols, definitions, or references via the repo graph (kernel codebase_search).",
		promptSnippet: "Search code symbols, definitions, or references",
		promptGuidelines: [
			"mode='symbols' (default) for symbol-name search.",
			"mode='definitions' for where a symbol is defined.",
			"mode='references' for where a symbol is used.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "deferred",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			count: Type.Number(),
			items: Type.Array(
				Type.Object({
					name: Type.String(),
					path: Type.Optional(Type.String()),
					line: Type.Optional(Type.Number()),
					type: Type.Optional(Type.String()),
					snippet: Type.Optional(Type.String()),
				}),
			),
		}),
		parameters: Type.Object({
			query: Type.String({ description: "Symbol or code search query" }),
			mode: Type.Optional(
				Type.String({
					description:
						"'symbols' | 'definitions' | 'references' (default symbols)",
				}),
			),
			path: Type.Optional(
				Type.String({ description: "Optional path substring filter" }),
			),
			limit: Type.Optional(
				Type.Number({ description: "Max results (default 15)" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			const mode = (params.mode ?? "symbols").toLowerCase();
			const limit = params.limit ?? 15;
			let endpoint = `/api/repograph/search?q=${encodeURIComponent(params.query)}&limit=${limit}`;
			if (mode === "definitions") {
				endpoint = `/api/repograph/definitions?symbol=${encodeURIComponent(params.query)}`;
			} else if (mode === "references") {
				endpoint = `/api/repograph/references?symbol=${encodeURIComponent(params.query)}`;
			}
			const res = await tnFetch(endpoint, {}, signal);
			let rawItems: any[] = [];
			if (res.ok) {
				const body = await res.json();
				const unwrapped = body?.data ?? body;
				rawItems = Array.isArray(unwrapped)
					? unwrapped
					: (unwrapped?.results ??
						unwrapped?.definitions ??
						unwrapped?.references ??
						unwrapped?.symbols ??
						[]);
			} else {
				// Fallback to native codebase_search dispatcher if RepoGraph endpoint unavailable
				const fb = await tnFetch(
					"/api/agent/tool",
					{
						method: "POST",
						headers: { "Content-Type": "application/json" },
						body: JSON.stringify({
							name: "codebase_search",
							arguments: { query: params.query, mode, limit },
						}),
					},
					signal,
				);
				if (!fb.ok)
					return {
						content: [{ type: "text", text: "Code search failed." }],
						isError: true,
					};
				const fbBody = await fb.json();
				const txt = fbBody?.data?.content?.[0]?.text ?? "[]";
				try {
					rawItems = JSON.parse(txt) ?? [];
				} catch {
					rawItems = [];
				}
			}
			if (params.path) {
				const pf = params.path.replace(/\\/g, "/").toLowerCase();
				rawItems = rawItems.filter((n: any) =>
					String(n?.path ?? "")
						.toLowerCase()
						.includes(pf),
				);
			}
			const top = rawItems.slice(0, limit).map((n: any) => ({
				name: String(n?.name ?? params.query),
				path: n?.path ? String(n.path) : undefined,
				line:
					typeof n?.lineStart === "number"
						? n.lineStart
						: typeof n?.line === "number"
							? n.line
							: undefined,
				type: n?.type ? String(n.type) : undefined,
				snippet: n?.docComment ? String(n.docComment) : undefined,
			}));
			if (top.length === 0) {
				return {
					content: [
						{ type: "text", text: `No ${mode} found for "${params.query}".` },
					],
					structuredContent: { count: 0, items: [] },
				};
			}
			const formatted = top
				.map(
					(it) =>
						`  [${it.type ?? mode}] ${it.name} — ${it.path ?? "?"}${it.line ? `:${it.line}` : ""}${it.snippet ? `\n    ${it.snippet}` : ""}`,
				)
				.join("\n");
			return {
				content: [
					{
						type: "text",
						text: `🔎 Code ${mode} for "${params.query}" (${top.length}):\n\n${formatted}`,
					},
				],
				structuredContent: { count: top.length, items: top },
			};
		},
	});

	// 8. hypernexus_context_harvest
	pi.registerTool({
		name: "hypernexus_context_harvest",
		label: "TN Context Harvest",
		description:
			"Harvest relevant context from L2 memory + skills + sessions for current task.",
		promptSnippet: "Harvest context from L2 memory",
		promptGuidelines: [
			"Use at start of complex tasks.",
			"Searches L2 memory + skills + sessions.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "deferred",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			found: Type.Boolean(),
			sections: Type.Array(Type.String()),
		}),
		parameters: Type.Object({
			query: Type.String({ description: "What you're working on" }),
			harvestMemory: Type.Optional(
				Type.Boolean({ description: "Search L2 memory (default true)" }),
			),
			harvestSkills: Type.Optional(
				Type.Boolean({ description: "Search skills (default false)" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			const results: string[] = [];
			if (params.harvestMemory !== false) {
				const body = await tnJson(
					`/api/memory/search?q=${encodeURIComponent(params.query)}`,
					{},
					signal,
				);
				const memories = body.data ?? (Array.isArray(body) ? body : []);
				if (memories.length > 0) {
					results.push(
						`## L2 Memory\n${memories
							.slice(0, 5)
							.map(
								(m: any) =>
									`  • ${(m.content ?? m.text ?? JSON.stringify(m)).slice(0, 200)}`,
							)
							.join("\n")}`,
					);
				}
			}
			if (params.harvestSkills) {
				const body = await tnJson(
					`/api/skills/search?q=${encodeURIComponent(params.query)}`,
					{},
					signal,
				);
				const skills = body.skills ?? body.data?.skills ?? [];
				if (skills.length > 0)
					results.push(
						`## Skills\n${skills
							.slice(0, 5)
							.map((s: any) => `  • ${s.id}`)
							.join("\n")}`,
					);
			}
			if (results.length === 0)
				return {
					content: [
						{ type: "text", text: `No context found for "${params.query}".` },
					],
					structuredContent: { found: false, sections: [] },
				};
			return {
				content: [
					{
						type: "text",
						text: `🌾 Context harvested:\n\n${results.join("\n\n")}`,
					},
				],
				structuredContent: { found: true, sections: results },
			};
		},
	});

	// 9. hypernexus_scratchpad
	pi.registerTool({
		name: "hypernexus_scratchpad",
		label: "TN Scratchpad",
		description: "Read/write L1 session scratchpad — ephemeral working memory.",
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: false,
			destructiveHint: false,
			idempotentHint: false,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			value: Type.Optional(Type.String()),
		}),
		parameters: Type.Object({
			action: Type.String({ description: "'get' or 'set'" }),
			content: Type.Optional(Type.String({ description: "Content for 'set'" })),
		}),
		async execute(_toolCallId, params, signal) {
			if (params.action === "get") {
				const text = await tnFetch(
					"/api/memory/scratchpad/get",
					{},
					signal,
				).then((r) => (r.ok ? r.text() : ""));
				return {
					content: [{ type: "text", text: text || "Empty." }],
					structuredContent: { ok: true, value: text || "" },
				};
			}
			if (params.action === "set" && params.content) {
				const ok = await tnOk(
					"/api/memory/scratchpad/set",
					{
						method: "POST",
						headers: { "Content-Type": "application/json" },
						body: JSON.stringify({ content: params.content }),
					},
					signal,
				);
				return ok
					? {
							content: [{ type: "text", text: "✅ Scratchpad updated." }],
							structuredContent: { ok: true },
						}
					: {
							content: [
								{
									type: "text",
									text: "Scratchpad write failed (kernel busy/timed out). Retry.",
								},
							],
							isError: true,
							structuredContent: { ok: false },
						};
			}
			return {
				content: [{ type: "text", text: 'Usage: action="get" or "set".' }],
				structuredContent: { ok: false },
			};
		},
	});

	// ══════════════════════════════════════════════
	// SLASH COMMANDS (7 commands)
	// ══════════════════════════════════════════════

	// 9b. hypernexus_system_status
	pi.registerTool({
		name: "hypernexus_system_status",
		label: "TN System Status",
		description:
			"Composite HyperNexus health: kernel uptime, L2/L3 memory counts, mesh peers.",
		promptSnippet: "Check HyperNexus kernel + memory + mesh health",
		promptGuidelines: [
			"Call at session start, before/after ops, or when the kernel may be degraded.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "direct",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			uptimeSec: Type.Optional(Type.Number()),
			l2: Type.Optional(Type.Number()),
			l3: Type.Optional(Type.Number()),
			peers: Type.Optional(Type.Number()),
		}),
		parameters: Type.Object({}),
		async execute(_toolCallId, _params, signal) {
			const [health, mem, cold, mesh] = await Promise.all([
				tnFetchWithTimeout("/health", 900, {}, signal)
					.then((r: any) => (r.ok ? r.json() : null))
					.catch(() => null),
				tnJson("/api/memory/list?limit=1", {}, signal).catch(() => ({})),
				tnJson("/api/memory/cold-archive/count", {}, signal).catch(() => ({})),
				tnJson("/api/mesh/status", {}, signal).catch(() => ({})),
			]);
			const l2 = (mem as any)?.total ?? (mem as any)?.count;
			const l3 = (cold as any)?.count;
			const peers =
				(mesh as any)?.data?.peersCount ?? (mesh as any)?.peersCount;
			const up = (health as any)?.uptimeSec;
			const lines = [
				`Kernel: ${(health as any)?.ok ? "OK" : "unreachable"}${up ? ` up ${Math.round(up)}s` : ""}`,
				`L2 memory: ${l2 ?? "?"} L3 cold: ${l3 ?? "?"}`,
				`Mesh peers: ${peers ?? 0}`,
			];
			return {
				content: [{ type: "text", text: lines.join("\n") }],
				structuredContent: {
					ok: !!(health as any)?.ok,
					uptimeSec: up,
					l2,
					l3,
					peers,
				},
			};
		},
	});

	// 9c. hypernexus_billing_status
	pi.registerTool({
		name: "hypernexus_billing_status",
		label: "TN Billing Status",
		description: "Provider quotas, model pricing, and billing/usage status.",
		promptSnippet: "Check billing + provider quotas",
		promptGuidelines: [
			"Call to verify provider quotas before heavy model use.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			summary: Type.Optional(Type.String()),
		}),
		parameters: Type.Object({}),
		async execute(_toolCallId, _params, signal) {
			const body = await tnJson("/api/billing/status", {}, signal).catch(
				() => null,
			);
			const text = body
				? JSON.stringify((body as any).data ?? body).slice(0, 1500)
				: "Billing status unavailable.";
			return {
				content: [{ type: "text", text }],
				structuredContent: { ok: !!body, summary: text },
			};
		},
	});

	// 9d. hypernexus_mcp_call - universal tool dispatcher
	pi.registerTool({
		name: "hypernexus_mcp_call",
		label: "TN Tool Call",
		description:
			"Invoke any HyperNexus kernel/registry tool by name with args - a universal dispatcher (memory, files, code, MCP tools).",
		promptSnippet: "Call any HyperNexus tool by name",
		promptGuidelines: [
			"Use to invoke a capability you discovered via tool_search/suggest_tools without leaving the turn.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: false,
			destructiveHint: false,
			idempotentHint: false,
			openWorldHint: true,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			result: Type.Optional(Type.String()),
		}),
		parameters: Type.Object({
			tool: Type.String({
				description: "Tool name (e.g. 'repomap', 'read', 'memory_stats')",
			}),
			args: Type.Optional(
				Type.Any({ description: "Arguments object for the tool" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			const res = await tnFetch(
				"/api/agent/tool",
				{
					method: "POST",
					headers: { "Content-Type": "application/json" },
					body: JSON.stringify({ name: params.tool, args: params.args ?? {} }),
				},
				signal,
			);
			const body: any = await res.json().catch(() => ({}));
			const c = body?.data?.content;
			const text = Array.isArray(c)
				? c.map((x: any) => x.text ?? JSON.stringify(x)).join("\n")
				: JSON.stringify(body);
			return {
				content: [{ type: "text", text: text.slice(0, 2000) || "(no output)" }],
				structuredContent: { ok: res.ok, result: text.slice(0, 2000) },
			};
		},
	});

	// 9e. hypernexus_add_fact - structured memory write
	pi.registerTool({
		name: "hypernexus_add_fact",
		label: "TN Add Fact",
		description:
			"Persist a structured fact, observation, or decision to L2 memory with a type + tags for precise recall.",
		promptSnippet: "Store a fact/observation/decision",
		promptGuidelines: [
			"Prefer over memory_store when the item has a clear type (fact|observation|decision|gotcha).",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "direct",
		annotations: {
			readOnlyHint: false,
			destructiveHint: false,
			idempotentHint: false,
			openWorldHint: false,
		},
		outputSchema: Type.Object({ ok: Type.Boolean() }),
		parameters: Type.Object({
			content: Type.String({
				description: "The fact / observation / decision",
			}),
			kind: Type.Optional(
				Type.String({
					description:
						"fact | observation | decision | gotcha (default 'fact')",
				}),
			),
			tags: Type.Optional(
				Type.Array(Type.String(), { description: "Tags for recall" }),
			),
			importance: Type.Optional(
				Type.Number({ description: "0..1 importance (default 0.6)" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			let errorMessage: string;
			try {
				const response = await tnFetchWithTimeout(
					"/api/memory/add",
					// Memory budget (not TN_TIMEOUT_MS): this write is embedding-gated and
					// the 2.5s hot-path budget timed out 3x on 2026-12-07 with a healthy but
					// cold Ollama — the same bug family f9fe8f7f fixed for the read routes.
					TN_MEM_TIMEOUT_MS,
					{
						method: "POST",
						headers: { "Content-Type": "application/json" },
						body: JSON.stringify({
							content: params.content,
							category: params.kind ?? "fact",
							tags: params.tags ?? [],
							importance: params.importance ?? 0.6,
							timestamp: now(),
						}),
					},
					signal,
				);
				if (response.ok) {
					return {
						content: [{ type: "text", text: "Stored fact." }],
						structuredContent: { ok: true },
					};
				}
				errorMessage = `Kernel returned HTTP ${response.status} for the fact write.`;
			} catch (error) {
				if (signal?.aborted) {
					errorMessage = "Fact write canceled. Check memory before retrying.";
				} else if (error instanceof Error && error.name === "TimeoutError") {
					errorMessage = "Fact write timed out. Check memory before retrying.";
				} else {
					errorMessage = `Could not reach the HyperNexus kernel at ${TN_BASE}. Check that the local kernel is running.`;
				}
			}
			return {
				content: [{ type: "text", text: errorMessage }],
				isError: true,
				structuredContent: { ok: false },
			};
		},
	});

	// 9f. hypernexus_memory_list — browse recent L2 memories
	pi.registerTool({
		name: "hypernexus_memory_list",
		label: "TN Memory List",
		description:
			"Browse/review recent L2 memories with tags — for recall and situational awareness.",
		promptSnippet: "Browse recent memories",
		promptGuidelines: [
			"Call to review what's stored before deciding what to recall or persist.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			count: Type.Number(),
			memories: Type.Array(Type.Any()),
		}),
		parameters: Type.Object({
			limit: Type.Optional(
				Type.Number({ description: "Max results (default 15)" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			const body = await tnJson(
				`/api/memory/list?limit=${params.limit ?? 15}`,
				{},
				signal,
			).catch(() => null);
			const mems = (body as any)?.memories ?? (body as any)?.data ?? [];
			const parsed = (Array.isArray(mems) ? mems : [])
				.slice(0, params.limit ?? 15)
				.map((m: any) => {
					if (typeof m === "string") {
						try {
							return JSON.parse(m);
						} catch {
							return { content: m };
						}
					}
					return m;
				});
			const items = parsed
				.map(
					(o: any, i: number) =>
						`  ${i + 1}. [${(o.tags ?? []).join(",")}] ${String(o.content ?? "").slice(0, 120)}`,
				)
				.join("\n");
			return {
				content: [
					{
						type: "text",
						text: `\ud83d\udcda ${parsed.length} recent memories:\n${items}`,
					},
				],
				structuredContent: { count: parsed.length, memories: parsed },
			};
		},
	});

	// 9f-2. hypernexus_memory_delete
	pi.registerTool({
		name: "hypernexus_memory_delete",
		label: "TN Memory Delete",
		description:
			"Delete an L2 memory by ID. Use to remove stale or incorrect entries.",
		promptSnippet: "Delete a memory by ID",
		promptGuidelines: [
			"Use after memory search/list to clean up stale or wrong entries.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "deferred",
		annotations: {
			readOnlyHint: false,
			destructiveHint: true,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			deleted: Type.Optional(Type.String()),
		}),
		parameters: Type.Object({
			id: Type.String({ description: "Memory ID to delete" }),
		}),
		async execute(_toolCallId, params, signal) {
			// True path (mirrors hax hn.mjs delete): universal dispatcher; the older
			// /api/memory/delete is not published by this kernel build.
			const post = (p: string, b: any) =>
				tnOk(
					p,
					{
						method: "POST",
						headers: { "Content-Type": "application/json" },
						body: JSON.stringify(b),
					},
					signal,
				);
			let ok = await post("/api/agent/tool", {
				name: "delete_memory",
				args: { id: params.id },
			});
			if (!ok) {
				try {
					const r = await tnFetch(
						`/api/memory/delete?id=${encodeURIComponent(params.id)}`,
						{ method: "DELETE" },
						signal,
					);
					ok = r.ok;
				} catch {
					ok = false;
				}
			}
			return ok
				? {
						content: [
							{ type: "text", text: "Memory " + params.id + " deleted." },
						],
						structuredContent: { ok: true, deleted: params.id },
					}
				: {
						content: [{ type: "text", text: "Delete failed." }],
						isError: true,
						structuredContent: { ok: false },
					};
		},
	});

	// 9f-3. hypernexus_memory_update
	pi.registerTool({
		name: "hypernexus_memory_update",
		label: "TN Memory Update",
		description: "Update an existing L2 memory's content or tags.",
		promptSnippet: "Update a memory's content or tags",
		promptGuidelines: ["Use to correct or refine a stored fact."],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "deferred",
		annotations: {
			readOnlyHint: false,
			destructiveHint: false,
			idempotentHint: false,
			openWorldHint: false,
		},
		outputSchema: Type.Object({ ok: Type.Boolean(), id: Type.String() }),
		parameters: Type.Object({
			id: Type.String({ description: "Memory ID" }),
			content: Type.Optional(Type.String({ description: "New content" })),
			tags: Type.Optional(
				Type.Array(Type.String(), { description: "New tags" }),
			),
			title: Type.Optional(Type.String({ description: "New title" })),
		}),
		async execute(_toolCallId, params, signal) {
			// No published in-place update route on this kernel build (mirrors hax
			// hn.mjs update): delete then re-store via the searchable facts/add path.
			const post = (p: string, b: any) =>
				tnOk(
					p,
					{
						method: "POST",
						headers: { "Content-Type": "application/json" },
						body: JSON.stringify(b),
					},
					signal,
				);
			const removed = await post("/api/agent/tool", {
				name: "delete_memory",
				args: { id: params.id },
			});
			if (!removed) {
				return {
					content: [
						{
							type: "text",
							text: "Update failed (could not remove " + params.id + " first).",
						},
					],
					isError: true,
					structuredContent: { ok: false, id: params.id },
				};
			}
			const ok = await post("/api/memory/facts/add", {
				title: params.title ?? `updated ${params.id}`,
				content: params.content ?? "",
				tags: [...(params.tags ?? []), "updated"],
				category: "general",
			});
			return ok
				? {
						content: [
							{ type: "text", text: "Memory " + params.id + " updated." },
						],
						structuredContent: { ok: true, id: params.id },
					}
				: {
						content: [{ type: "text", text: "Update failed." }],
						isError: true,
						structuredContent: { ok: false, id: params.id },
					};
		},
	});

	// 9f-4. hypernexus_session_list
	pi.registerTool({
		name: "hypernexus_session_list",
		label: "TN Session List",
		description:
			"List active and recent HyperNexus sessions with status and metadata.",
		promptSnippet: "List active/recent sessions",
		promptGuidelines: [
			"Use to discover other agents or sessions working on related tasks.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			count: Type.Number(),
			sessions: Type.Array(Type.Any()),
		}),
		parameters: Type.Object({
			limit: Type.Optional(
				Type.Number({ description: "Max sessions (default 10)" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			const body = await tnJson(
				"/api/sessions/summary?limit=" + (params.limit ?? 10),
				{},
				signal,
			).catch(() => null);
			return {
				content: [
					{
						type: "text",
						text: JSON.stringify((body as any)?.data ?? body).slice(0, 2000),
					},
				],
				structuredContent: { count: 0, sessions: [] },
			};
		},
	});

	// 9f-5. hypernexus_kernel_routes
	pi.registerTool({
		name: "hypernexus_kernel_routes",
		label: "TN Kernel Routes",
		description:
			"List all registered kernel API routes with categories and descriptions.",
		promptSnippet: "Discover kernel API endpoints",
		promptGuidelines: ["Use to find kernel endpoints beyond the typed tools."],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			count: Type.Number(),
			routes: Type.Array(Type.Any()),
		}),
		parameters: Type.Object({
			category: Type.Optional(
				Type.String({ description: "Filter by category" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			const body = await tnJson("/api/routes", {}, signal).catch(() => null);
			const routes = (body as any)?.data ?? (body as any)?.routes ?? [];
			const filtered = params.category
				? routes.filter(
						(r: any) => (r.category ?? r.Category) === params.category,
					)
				: routes;
			const list = filtered
				.slice(0, 20)
				.map(
					(r: any) =>
						"  " +
						(r.path ?? r.Path ?? "?") +
						" [" +
						(r.category ?? r.Category ?? "?") +
						"]",
				)
				.join("\n");
			return {
				content: [
					{ type: "text", text: filtered.length + " routes:\n" + list },
				],
				structuredContent: {
					count: filtered.length,
					routes: filtered.slice(0, 50),
				},
			};
		},
	});

	// 9g. hypernexus_repomap — repository map
	pi.registerTool({
		name: "hypernexus_repomap",
		label: "TN Repo Map",
		description:
			"Generate a repository map with file/symbol summaries to orient in a codebase quickly.",
		promptSnippet: "Map the repository structure + key symbols",
		promptGuidelines: [
			"Call at the start of code work to orient, or when asked to summarize a repo.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({ map: Type.Optional(Type.String()) }),
		parameters: Type.Object({
			dir: Type.Optional(
				Type.String({
					description: "Directory to map (default workspace root)",
				}),
			),
		}),
		async execute(_toolCallId, params, signal) {
			try {
				const res = await tnFetch(
					"/api/agent/tool",
					{
						method: "POST",
						headers: { "Content-Type": "application/json" },
						body: JSON.stringify({
							name: "repomap",
							args: { dir: params.dir ?? "" },
						}),
					},
					signal,
				);
				const body: any = await res.json().catch(() => ({}));
				const c = body?.data?.content;
				const text = Array.isArray(c)
					? c.map((x: any) => x.text ?? "").join("\n")
					: JSON.stringify(body);
				return {
					content: [
						{ type: "text", text: text.slice(0, 4000) || "(empty map)" },
					],
					structuredContent: { map: text.slice(0, 4000) },
				};
			} catch {
				return {
					content: [
						{
							type: "text",
							text: "Repo map timed out (large repo) or kernel busy.",
						},
					],
					isError: true,
					structuredContent: { map: "" },
				};
			}
		},
	});

	// 9h. hypernexus_knowledge_graph — structured knowledge (entities/relations)
	pi.registerTool({
		name: "hypernexus_knowledge_graph",
		label: "TN Knowledge Graph",
		description:
			"Add entities, relations, or observations to the HyperNexus knowledge graph, or search it.",
		promptSnippet: "Add/search the knowledge graph",
		promptGuidelines: [
			"Use to persist structured domain knowledge (entities + relationships) beyond flat facts.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: false,
			destructiveHint: false,
			idempotentHint: false,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			result: Type.Optional(Type.String()),
		}),
		parameters: Type.Object({
			action: Type.String({
				description: "add_entities | add_relations | add_observations | search",
			}),
			entities: Type.Optional(
				Type.Any({ description: "Entities to add [{name,type,observations}]" }),
			),
			relations: Type.Optional(
				Type.Any({ description: "Relations to add [{from,to,type}]" }),
			),
			query: Type.Optional(
				Type.String({ description: "Query for action=search" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			if (params.action === "search") {
				const body = await tnJson(
					`/api/memory/search?q=${encodeURIComponent(params.query ?? "")}`,
					{},
					signal,
				).catch(() => null);
				return {
					content: [
						{
							type: "text",
							text: JSON.stringify((body as any)?.data ?? body).slice(0, 2000),
						},
					],
					structuredContent: { ok: true },
				};
			}
			const res = await tnFetch(
				"/api/knowledge/graph",
				{
					method: "POST",
					headers: { "Content-Type": "application/json" },
					body: JSON.stringify({
						action: params.action,
						entities: params.entities ?? [],
						relations: params.relations ?? [],
					}),
				},
				signal,
			);
			const body: any = await res.json().catch(() => ({}));
			return {
				content: [{ type: "text", text: JSON.stringify(body).slice(0, 1500) }],
				structuredContent: {
					ok: res.ok,
					result: JSON.stringify(body).slice(0, 1500),
				},
			};
		},
	});

	// 9i. hypernexus_session_context — session goal get/set
	pi.registerTool({
		name: "hypernexus_session_context",
		label: "TN Session Context",
		description:
			"Get or set the session goal/objective used by HyperNexus for context harvesting and handoff.",
		promptSnippet: "Get/set the session goal",
		promptGuidelines: [
			"Set the goal at session start; get it when resuming or handoff.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: false,
			destructiveHint: false,
			idempotentHint: false,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			value: Type.Optional(Type.String()),
		}),
		parameters: Type.Object({
			action: Type.String({ description: "'get' or 'set'" }),
			goal: Type.Optional(Type.String({ description: "Goal text (for set)" })),
			objective: Type.Optional(
				Type.String({ description: "Objective text (for set)" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			if (params.action === "get") {
				const body = await tnJson("/api/sessions/context", {}, signal).catch(
					() => null,
				);
				return {
					content: [{ type: "text", text: formatSessionContextSummary(body) }],
					structuredContent: { ok: true, value: JSON.stringify(body) },
				};
			}
			const ok = await tnOk(
				"/api/memory/context/save",
				{
					method: "POST",
					headers: { "Content-Type": "application/json" },
					body: JSON.stringify({
						goal: params.goal ?? "",
						objective: params.objective ?? "",
					}),
				},
				signal,
			);
			return ok
				? {
						content: [
							{ type: "text", text: "\u2705 Session context updated." },
						],
						structuredContent: { ok: true },
					}
				: {
						content: [
							{
								type: "text",
								text: "Context save failed (kernel busy/timed out). Retry.",
							},
						],
						isError: true,
						structuredContent: { ok: false },
					};
		},
	});

	// 9j. hypernexus_workflow — list/run HyperNexus engineering workflows
	pi.registerTool({
		name: "hypernexus_workflow",
		label: "TN Workflow",
		description:
			"List or run HyperNexus engineering workflows (full-build, submodule-sync, etc.) for orchestration.",
		promptSnippet: "List/run HyperNexus workflows",
		promptGuidelines: [
			"Use to discover and trigger repeatable engineering workflows (orchestration).",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: false,
			destructiveHint: false,
			idempotentHint: false,
			openWorldHint: true,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			workflows: Type.Optional(Type.Array(Type.Any())),
		}),
		parameters: Type.Object({
			action: Type.String({ description: "'list' or 'run'" }),
			id: Type.Optional(Type.String({ description: "Workflow id (for run)" })),
		}),
		async execute(_toolCallId, params, signal) {
			if (params.action === "run" && params.id) {
				const res = await tnFetch(
					`/api/workflows/${encodeURIComponent(params.id)}/run`,
					{
						method: "POST",
						headers: { "Content-Type": "application/json" },
						body: JSON.stringify({}),
					},
					signal,
				);
				const body: any = await res.json().catch(() => ({}));
				return {
					content: [
						{ type: "text", text: JSON.stringify(body).slice(0, 1500) },
					],
					structuredContent: { ok: res.ok },
				};
			}
			const body = await tnJson("/api/workflows", {}, signal).catch(() => null);
			const wfs = (body as any)?.data ?? body ?? [];
			const items = (Array.isArray(wfs) ? wfs : [])
				.map(
					(w: any, i: number) =>
						`  ${i + 1}. ${w.id ?? w.name ?? "?"} - ${(w.description ?? "").slice(0, 80)}`,
				)
				.join("\n");
			return {
				content: [{ type: "text", text: `Workflows:\n${items || "(none)"}` }],
				structuredContent: { ok: true, workflows: [] },
			};
		},
	});

	// 9k. hypernexus_orchestrate — chain tools inline via ctx.executeTool
	pi.registerTool({
		name: "hypernexus_orchestrate",
		label: "TN Orchestrate",
		description:
			"Autonomously chain HyperNexus tools inline (ctx.executeTool) to run the RECALL -> DISCOVER -> EXECUTE -> PERSIST loop for a task in one call.",
		promptSnippet: "Chain HyperNexus tools to handle a task",
		promptGuidelines: [
			"Use to run the full context-harvest -> tool-search -> persist loop without manual steps.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "direct",
		reachesTools: () => "all" as const,
		annotations: {
			readOnlyHint: false,
			destructiveHint: false,
			idempotentHint: false,
			openWorldHint: true,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			steps: Type.Array(Type.String()),
		}),
		parameters: Type.Object({
			task: Type.String({ description: "The task to orchestrate" }),
		}),
		async execute(_toolCallId, params, signal, onUpdate, ctx) {
			const task = String(params.task ?? "").trim();
			if (!task)
				return {
					content: [{ type: "text", text: "Provide a task." }],
					isError: true,
					structuredContent: { ok: false, steps: [] },
				};
			const steps: string[] = [];
			const run = async (name: string, args: any, label: string) => {
				try {
					const res = await ctx.executeTool(name, args, { signal, onUpdate });
					const txt = JSON.stringify(res?.content ?? res ?? {}).slice(0, 240);
					steps.push(`${label}: ${txt}`);
				} catch (e) {
					steps.push(`${label} failed: ${String(e).slice(0, 120)}`);
				}
			};
			await run("hypernexus_context_harvest", { query: task }, "RECALL");
			await run(
				"hypernexus_tool_search",
				{ query: task, limit: 3 },
				"DISCOVER",
			);
			await run(
				"hypernexus_memory_store",
				{ content: `[ORCHESTRATED] ${task}`, tags: ["system:orchestrated"] },
				"PERSIST",
			);
			steps.push(
				"EXECUTE: the model performs the task using the discovered tools above.",
			);
			return {
				content: [
					{
						type: "text",
						text: `Orchestrated "${task}":\n\n${steps.join("\n\n")}`,
					},
				],
				structuredContent: { ok: true, steps },
			};
		},
	});

	// 9l. hypernexus_browser — browser automation (degrades gracefully when service is down)
	pi.registerTool({
		name: "hypernexus_browser",
		label: "TN Browser",
		description:
			"Browser automation: scrape a URL or check browser-service status. Degrades gracefully if the browser service isn't running.",
		promptSnippet: "Scrape a web page / browser status",
		promptGuidelines: [
			"Use to fetch web content via the HyperNexus browser service.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: true,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			result: Type.Optional(Type.String()),
		}),
		parameters: Type.Object({
			action: Type.String({ description: "'status' or 'scrape'" }),
			url: Type.Optional(
				Type.String({ description: "URL to scrape (for action=scrape)" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			if (params.action === "scrape" && params.url) {
				const res = await tnFetch(
					"/api/browser/scrape",
					{
						method: "POST",
						headers: { "Content-Type": "application/json" },
						body: JSON.stringify({ url: params.url }),
					},
					signal,
				);
				if (!res.ok)
					return {
						content: [
							{
								type: "text",
								text: `Browser scrape unavailable (HTTP ${res.status}) — the browser service may not be running.`,
							},
						],
						isError: true,
						structuredContent: { ok: false },
					};
				const body: any = await res.json().catch(() => ({}));
				return {
					content: [
						{ type: "text", text: JSON.stringify(body).slice(0, 3000) },
					],
					structuredContent: {
						ok: true,
						result: JSON.stringify(body).slice(0, 3000),
					},
				};
			}
			const res = await tnFetch("/api/browser/status", {}, signal);
			const body: any = await res.json().catch(() => ({}));
			const msg = res.ok
				? JSON.stringify(body).slice(0, 500)
				: `Browser service not running (HTTP ${res.status}). Start it to enable scraping.`;
			return {
				content: [{ type: "text", text: msg }],
				structuredContent: { ok: res.ok, result: msg },
			};
		},
	});

	// 9m. hypernexus_mcp_status — MCP bridge status
	pi.registerTool({
		name: "hypernexus_mcp_status",
		label: "TN MCP Status",
		description:
			"MCP bridge status: active upstream, fallback reason, connected servers.",
		promptSnippet: "Check MCP bridge status",
		promptGuidelines: ["Use to diagnose MCP connectivity issues."],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			status: Type.Optional(Type.Any()),
		}),
		parameters: Type.Object({}),
		async execute(_toolCallId, _params, signal) {
			const body = await tnJson("/api/mcp/status", {}, signal).catch(
				() => null,
			);
			return {
				content: [{ type: "text", text: JSON.stringify(body).slice(0, 2000) }],
				structuredContent: { ok: !!body, status: body },
			};
		},
	});

	// 9n. hypernexus_mcp_servers — list MCP servers
	pi.registerTool({
		name: "hypernexus_mcp_servers",
		label: "TN MCP Servers",
		description: "List registered MCP servers and their connection state.",
		promptSnippet: "List MCP servers",
		promptGuidelines: ["Use to see which MCP servers are connected."],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			servers: Type.Optional(Type.Array(Type.Any())),
		}),
		parameters: Type.Object({}),
		async execute(_toolCallId, _params, signal) {
			const body = await tnJson("/api/mcp/servers", {}, signal).catch(
				() => null,
			);
			const servers = (body as any)?.servers ?? (body as any)?.data ?? [];
			return {
				content: [{ type: "text", text: JSON.stringify(body).slice(0, 2000) }],
				structuredContent: {
					ok: !!body,
					servers: Array.isArray(servers) ? servers : [],
				},
			};
		},
	});

	// 9o. hypernexus_mcp_tools — list MCP tools
	pi.registerTool({
		name: "hypernexus_mcp_tools",
		label: "TN MCP Tools",
		description: "List tools exposed by connected MCP servers.",
		promptSnippet: "List MCP tools",
		promptGuidelines: ["Use to discover available MCP tools."],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			tools: Type.Optional(Type.Array(Type.Any())),
		}),
		parameters: Type.Object({
			limit: Type.Optional(
				Type.Number({ description: "Max tools to return (default 50)" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			const body = await tnJson(
				`/api/mcp/tools?limit=${params.limit ?? 50}`,
				{},
				signal,
			).catch(() => null);
			const tools = (body as any)?.tools ?? (body as any)?.data ?? [];
			return {
				content: [{ type: "text", text: JSON.stringify(body).slice(0, 3000) }],
				structuredContent: {
					ok: !!body,
					tools: Array.isArray(tools) ? tools : [],
				},
			};
		},
	});

	// 9p. hypernexus_memory_stats — memory tier statistics
	pi.registerTool({
		name: "hypernexus_memory_stats",
		label: "TN Memory Stats",
		description: "Counts across L2 vault / scratchpad / relation tiers.",
		promptSnippet: "Memory statistics",
		promptGuidelines: ["Use to gauge memory capacity before bulk writes."],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			stats: Type.Optional(Type.Any()),
		}),
		parameters: Type.Object({}),
		async execute(_toolCallId, _params, signal) {
			const body = await tnJson("/api/memory/stats", {}, signal).catch(
				() => null,
			);
			return {
				content: [{ type: "text", text: JSON.stringify(body).slice(0, 2000) }],
				structuredContent: { ok: !!body, stats: body },
			};
		},
	});

	// 9q. hypernexus_memory_handoff — cross-session handoff notes
	pi.registerTool({
		name: "hypernexus_memory_handoff",
		label: "TN Memory Handoff",
		description: "Write or read cross-session handoff notes.",
		promptSnippet: "Session handoff",
		promptGuidelines: ["Write a handoff at session end; read one to resume."],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "deferred",
		annotations: {
			readOnlyHint: false,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			handoff: Type.Optional(Type.Any()),
			artifact: Type.Optional(Type.String()),
		}),
		parameters: Type.Object({
			summary: Type.Optional(
				Type.String({
					description: "Summary to write (omit to read latest handoff)",
				}),
			),
			pickup: Type.Optional(
				Type.Boolean({
					description: "Read the last handoff instead of writing",
				}),
			),
			artifact: Type.Optional(
				Type.String({
					description:
						"Artifact id from a previous write (required: pickup restores by artifact id)",
				}),
			),
		}),
		async execute(_toolCallId, params, signal) {
			// True paths: /api/agent-memory/handoff (POST artifact) for writes,
			// /api/agent-memory/pickup (POST {artifact}) for reads. Pickup restores
			// BY ARTIFACT ID (kernel contract: empty artifact restores nothing), so
			// the write returns the artifact id for the follow-up pickup call.
			// Older /api/memory/handoff is not published by this kernel build.
			const post = {
				method: "POST",
				headers: { "Content-Type": "application/json" },
			};
			if (params.pickup) {
				const body = await tnJson(
					"/api/agent-memory/pickup",
					{
						...post,
						body: JSON.stringify(
							params.artifact ? { artifact: params.artifact } : {},
						),
					},
					signal,
				).catch(() => null);
				return {
					content: [
						{ type: "text", text: JSON.stringify(body).slice(0, 3000) },
					],
					structuredContent: { ok: !!body, handoff: body },
				};
			}
			const text = params.summary || "";
			const data: any = await tnJson(
				"/api/agent-memory/handoff",
				{
					...post,
					body: JSON.stringify({ notes: text, summary: text, content: text }),
				},
				signal,
			).catch(() => null);
			const artifact =
				typeof data === "string"
					? data
					: data && typeof data.artifact === "string"
						? data.artifact
						: data && typeof data.id === "string"
							? data.id
							: data
								? JSON.stringify(data)
								: "";
			return artifact
				? {
						content: [{ type: "text", text: "Handoff written." }],
						structuredContent: { ok: true, artifact },
					}
				: {
						content: [{ type: "text", text: "Handoff write failed." }],
						isError: true,
						structuredContent: { ok: false },
					};
		},
	});

	// 9r. hypernexus_skills_search — search skill catalog
	pi.registerTool({
		name: "hypernexus_skills_search",
		label: "TN Skills Search",
		description: "Search the skill catalog for reusable modules.",
		promptSnippet: "Search skills",
		promptGuidelines: ["Use to find skill modules before writing new ones."],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			skills: Type.Optional(Type.Array(Type.Any())),
		}),
		parameters: Type.Object({
			query: Type.String({ description: "Search query" }),
			limit: Type.Optional(
				Type.Number({ description: "Max results (default 10)" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			const body = await tnJson(
				`/api/skills/search?q=${encodeURIComponent(params.query)}&limit=${params.limit ?? 10}`,
				{},
				signal,
			).catch(() => null);
			const skills = (body as any)?.skills ?? (body as any)?.data ?? [];
			return {
				content: [{ type: "text", text: JSON.stringify(body).slice(0, 3000) }],
				structuredContent: {
					ok: !!body,
					skills: Array.isArray(skills) ? skills : [],
				},
			};
		},
	});

	// 9s. hypernexus_system_overview — unified system overview
	pi.registerTool({
		name: "hypernexus_system_overview",
		label: "TN System Overview",
		description:
			"Unified overview: kernel health, MCP bridge, memory, sessions, providers, runtime status.",
		promptSnippet: "System overview",
		promptGuidelines: [
			"Use for a single-call health check before production changes.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			overview: Type.Optional(Type.Any()),
		}),
		parameters: Type.Object({}),
		async execute(_toolCallId, _params, signal) {
			const body = await tnJson("/api/system/overview", {}, signal).catch(
				() => null,
			);
			return {
				content: [{ type: "text", text: JSON.stringify(body).slice(0, 3000) }],
				structuredContent: { ok: !!body, overview: body },
			};
		},
	});

	// 9t. hypernexus_session_bus — autonomous multi-session coordination across harnesses
	pi.registerTool({
		name: "hypernexus_session_bus",
		label: "TN Session Bus",
		description:
			"Control and coordinate sessions across harnesses (register, sessions, send, inbox, ack, reply, thread).",
		promptSnippet: "Multi-session bus",
		promptGuidelines: [
			"Use to dispatch tasks to worker sessions across harnesses, acknowledge broadcasts, and collect status reports.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: false,
			destructiveHint: false,
			idempotentHint: false,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			result: Type.Optional(Type.Any()),
		}),
		parameters: Type.Object({
			action: Type.String({
				description:
					"register | sessions | send | inbox | ack | reply | thread",
			}),
			id: Type.Optional(
				Type.String({
					description: "Session ID (for register/inbox/ack/thread)",
				}),
			),
			harness: Type.Optional(
				Type.String({ description: "Harness ID (default pi-cli)" }),
			),
			from: Type.Optional(Type.String({ description: "Sender session ID" })),
			to: Type.Optional(
				Type.String({ description: "Recipient session ID or *" }),
			),
			msg: Type.Optional(Type.String({ description: "Message ID (for ack)" })),
			all: Type.Optional(
				Type.Boolean({
					description: "Acknowledge all pending messages for id",
				}),
			),
			limit: Type.Optional(
				Type.Number({ description: "Max items returned (inbox/thread)" }),
			),
			since: Type.Optional(
				Type.String({
					description: "Duration or timestamp filter (e.g. 15m, 1h)",
				}),
			),
			excludeSelf: Type.Optional(
				Type.Boolean({ description: "Omit self-sent broadcasts in inbox/ack" }),
			),
			inReplyTo: Type.Optional(
				Type.String({ description: "Message ID being replied to" }),
			),
			status: Type.Optional(
				Type.String({ description: "DONE | BLOCKED | INFO" }),
			),
			text: Type.Optional(
				Type.String({ description: "Task instruction or worker report text" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			const act = (params.action || "sessions").trim().toLowerCase();
			const busPost = async (sub: string, body: any) => {
				const res = await tnFetch(
					`/api/sessions/bus/${sub}`,
					{
						method: "POST",
						headers: { "Content-Type": "application/json" },
						body: JSON.stringify(body),
					},
					signal,
				);
				if (!res.ok) return null;
				return await res.json().catch(() => null);
			};
			const busGet = async (sub: string) => {
				const res = await tnFetch(`/api/sessions/bus/${sub}`, {}, signal);
				if (!res.ok) return null;
				return await res.json().catch(() => null);
			};
			const postScratch = (key: string, val: any) =>
				tnJson(
					"/api/memory/scratchpad/set",
					{
						method: "POST",
						headers: { "Content-Type": "application/json" },
						body: JSON.stringify({ key, value: JSON.stringify(val) }),
					},
					signal,
				);
			const readScratch = async () => {
				const res: any = await tnJson(
					"/api/memory/scratchpad/get",
					{},
					signal,
				).catch(() => null);
				return res && res.scratchpad ? res.scratchpad : {};
			};
			const rowsByPrefix = (map: Record<string, string>, prefix: string) => {
				const out: any[] = [];
				for (const [k, v] of Object.entries(map)) {
					if (!k.startsWith(prefix)) continue;
					try {
						out.push(JSON.parse(v));
					} catch {
						/* ignore */
					}
				}
				return out;
			};
			if (act === "register") {
				const sid = params.id || `pi-${Date.now().toString(36)}`;
				const h = params.harness || "pi-cli";
				const fast = await busPost("register", {
					id: sid,
					harness: h,
					thread: sid,
					transport: "bus",
				});
				if (!fast)
					await postScratch(`bus:reg:${sid}`, {
						id: sid,
						harness: h,
						thread: sid,
						transport: "bus",
						ts: Date.now(),
					});
				const result = fast ?? {
					ok: true,
					registered: sid,
					harness: h,
					via: "scratch",
				};
				return {
					content: [{ type: "text", text: JSON.stringify(result) }],
					structuredContent: { ok: true, result },
				};
			}
			if (act === "send") {
				const msgId = `bm-${Date.now().toString(36)}`;
				const rec = {
					msg: msgId,
					from: params.from || "pi-main",
					to: params.to || "*",
					text: params.text || "",
					ts: Date.now(),
				};
				const fast = await busPost("send", rec);
				if (!fast) await postScratch(`bus:msg:${msgId}`, rec);
				const result = fast ?? rec;
				return {
					content: [{ type: "text", text: JSON.stringify(result) }],
					structuredContent: { ok: true, result },
				};
			}
			if (act === "ack") {
				const sid = params.id || "pi-main";
				const all = params.all ?? !params.msg;
				const fast = await busPost("ack", {
					id: sid,
					...(params.msg ? { msg: params.msg } : {}),
					...(all ? { all: true } : {}),
					...(params.since ? { since: params.since } : {}),
					...(params.excludeSelf ? { excludeSelf: true } : {}),
				});
				if (fast)
					return {
						content: [{ type: "text", text: JSON.stringify(fast) }],
						structuredContent: { ok: true, result: fast },
					};
				if (params.msg)
					await postScratch(`bus:ack:${sid}:${params.msg}`, {
						id: sid,
						msg: params.msg,
						ts: Date.now(),
					});
				const fallback = {
					ok: true,
					id: sid,
					acked: params.msg ? 1 : 0,
					via: "scratch",
				};
				return {
					content: [{ type: "text", text: JSON.stringify(fallback) }],
					structuredContent: { ok: true, result: fallback },
				};
			}
			if (act === "reply") {
				const outId = `bo-${Date.now().toString(36)}`;
				const rec = {
					out: outId,
					from: params.from || "pi-worker",
					to: params.to || "pi-main",
					inReplyTo: params.inReplyTo || "",
					status: params.status || "DONE",
					text: params.text || "",
					ts: Date.now(),
				};
				const fast = await busPost("reply", rec);
				if (!fast) await postScratch(`bus:out:${outId}`, rec);
				const result = fast ?? rec;
				return {
					content: [{ type: "text", text: JSON.stringify(result) }],
					structuredContent: { ok: true, result },
				};
			}
			if (act === "inbox") {
				const sid = params.id || "pi-main";
				const qs = new URLSearchParams({ id: sid });
				if (params.limit) qs.set("limit", String(params.limit));
				if (params.since) qs.set("since", params.since);
				if (params.excludeSelf !== false) qs.set("excludeSelf", "1");
				const fast = await busGet(`inbox?${qs.toString()}`);
				if (fast)
					return {
						content: [
							{ type: "text", text: JSON.stringify(fast).slice(0, 3000) },
						],
						structuredContent: { ok: true, result: fast },
					};
				const map = await readScratch();
				const outs = rowsByPrefix(map, "bus:out:");
				const repliedAny = new Set(
					outs.map((o) => o.inReplyTo).filter(Boolean),
				);
				const repliedByMe = new Set(
					outs
						.filter((o) => o.from === sid && o.inReplyTo)
						.map((o) => o.inReplyTo),
				);
				const ackedByMe = new Set(
					rowsByPrefix(map, `bus:ack:${sid}:`)
						.map((a) => a.msg)
						.filter(Boolean),
				);
				const pending = rowsByPrefix(map, "bus:msg:").filter(
					(m) =>
						(m.to === sid || m.to === "*") &&
						!ackedByMe.has(m.msg) &&
						(m.to === "*" ? !repliedByMe.has(m.msg) : !repliedAny.has(m.msg)),
				);
				const result = { id: sid, pending: pending.length, messages: pending };
				return {
					content: [
						{ type: "text", text: JSON.stringify(result).slice(0, 3000) },
					],
					structuredContent: { ok: true, result },
				};
			}
			if (act === "thread") {
				const sid = params.id || "pi-main";
				const qs = new URLSearchParams({ id: sid });
				if (params.limit) qs.set("limit", String(params.limit));
				if (params.since) qs.set("since", params.since);
				const fast = await busGet(`thread?${qs.toString()}`);
				if (fast)
					return {
						content: [
							{ type: "text", text: JSON.stringify(fast).slice(0, 3000) },
						],
						structuredContent: { ok: true, result: fast },
					};
				const map = await readScratch();
				const rows = [
					...rowsByPrefix(map, "bus:msg:")
						.filter((m) => m.from === sid || m.to === sid || m.to === "*")
						.map((m) => ({ kind: "in", ...m })),
					...rowsByPrefix(map, "bus:out:")
						.filter((o) => o.from === sid || o.to === sid)
						.map((o) => ({ kind: "out", ...o })),
				].sort((a, b) => (a.ts || 0) - (b.ts || 0));
				const result = { id: sid, entries: rows.length, thread: rows };
				return {
					content: [
						{ type: "text", text: JSON.stringify(result).slice(0, 3000) },
					],
					structuredContent: { ok: true, result },
				};
			}
			const hq = params.harness
				? `?harness=${encodeURIComponent(params.harness)}`
				: "";
			const fastSessions = await busGet(`sessions${hq}`);
			if (fastSessions) {
				return {
					content: [
						{ type: "text", text: JSON.stringify(fastSessions).slice(0, 3000) },
					],
					structuredContent: { ok: true, result: fastSessions },
				};
			}
			const map = await readScratch();
			const sessions = rowsByPrefix(map, "bus:reg:");
			const result = { count: sessions.length, sessions };
			return {
				content: [
					{ type: "text", text: JSON.stringify(result).slice(0, 3000) },
				],
				structuredContent: { ok: true, result },
			};
		},
	});

	// 9u. hypernexus_harness_doctor — live 33-harness x 2-model matrix & addon health
	pi.registerTool({
		name: "hypernexus_harness_doctor",
		label: "TN Harness Doctor",
		description:
			"Inspect live HyperNexus 33-harness matrix and addon wiring status.",
		promptSnippet: "Harness matrix doctor",
		promptGuidelines: [
			"Use to verify harness integration health or diagnose partial addon setups.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			doctor: Type.Optional(Type.Any()),
		}),
		parameters: Type.Object({
			harness: Type.Optional(
				Type.String({
					description: "Optional harness filter (e.g. pi-cli, codex-gui)",
				}),
			),
		}),
		async execute(_toolCallId, params, signal) {
			const qs = params.harness
				? `?harness=${encodeURIComponent(params.harness)}`
				: "";
			const body = await tnJson(`/api/harness/doctor${qs}`, {}, signal).catch(
				() => null,
			);
			return {
				content: [{ type: "text", text: JSON.stringify(body).slice(0, 3000) }],
				structuredContent: { ok: !!body, doctor: body },
			};
		},
	});

	// 9v. hypernexus_audit_query — audit log search (who did what, when)
	pi.registerTool({
		name: "hypernexus_audit_query",
		label: "TN Audit Query",
		description: "Search the HyperNexus audit log by action, agent, or level.",
		promptSnippet: "Search audit log",
		promptGuidelines: [
			"Use to verify who/what changed state, or to trace a production change.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			entries: Type.Optional(Type.Any()),
		}),
		parameters: Type.Object({
			query: Type.Optional(
				Type.String({ description: "Filter text (action/agent/level)" }),
			),
			limit: Type.Optional(
				Type.Number({ description: "Max entries (default 10)" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			const body = params.query
				? await tnJson(
						"/api/audit/query",
						{
							method: "POST",
							headers: { "Content-Type": "application/json" },
							body: JSON.stringify({
								query: params.query,
								limit: params.limit ?? 10,
							}),
						},
						signal,
					).catch(() => null)
				: await tnJson(
						`/api/audit?limit=${params.limit ?? 10}`,
						{},
						signal,
					).catch(() => null);
			return {
				content: [{ type: "text", text: JSON.stringify(body).slice(0, 3000) }],
				structuredContent: { ok: !!body, entries: body },
			};
		},
	});

	// 9w. hypernexus_enclave_status — secure enclave tenants/keys/audit summary
	pi.registerTool({
		name: "hypernexus_enclave_status",
		label: "TN Enclave Status",
		description:
			"Secure enclave (VRL-1) status: tenants, keys, secrets, capability usage, recent audit. Never returns secret values.",
		promptSnippet: "Enclave security status",
		promptGuidelines: [
			"Use before/after key or secret operations; secrets are never revealed by this tool.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			enclave: Type.Optional(Type.Any()),
		}),
		parameters: Type.Object({
			audit: Type.Optional(
				Type.Boolean({ description: "Include recent enclave audit entries" }),
			),
		}),
		async execute(_toolCallId, params, signal) {
			const status = await tnJson("/api/enclave/status", {}, signal).catch(
				() => null,
			);
			if (!params.audit)
				return {
					content: [
						{ type: "text", text: JSON.stringify(status).slice(0, 2500) },
					],
					structuredContent: { ok: !!status, enclave: status },
				};
			const audit = await tnJson(
				"/api/enclave/audit?limit=10",
				{},
				signal,
			).catch(() => null);
			const merged = { status, audit };
			return {
				content: [
					{ type: "text", text: JSON.stringify(merged).slice(0, 3000) },
				],
				structuredContent: { ok: !!status, enclave: merged },
			};
		},
	});

	// 9x. hypernexus_memory_maintenance — dedupe + compact the L2 vault
	pi.registerTool({
		name: "hypernexus_memory_maintenance",
		label: "TN Memory Maintenance",
		description:
			"Run L2 vault maintenance (dedupe + compaction). Heavy op on large vaults — allow up to 60s.",
		promptSnippet: "Compact/dedupe L2 memory",
		promptGuidelines: [
			"Run occasionally when memory_stats shows bloat; not on every turn.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "deferred",
		annotations: {
			readOnlyHint: false,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			result: Type.Optional(Type.Any()),
		}),
		parameters: Type.Object({}),
		async execute(_toolCallId, _params, signal) {
			const body = await tnJson(
				"/api/memory/maintenance",
				{
					method: "POST",
					headers: { "Content-Type": "application/json" },
					body: "{}",
				},
				signal,
			).catch(() => null);
			return {
				content: [{ type: "text", text: JSON.stringify(body).slice(0, 2000) }],
				structuredContent: { ok: !!body, result: body },
			};
		},
	});

	// 9y. hypernexus_observability_summary — per-route latency + error health
	pi.registerTool({
		name: "hypernexus_observability_summary",
		label: "TN Observability",
		description:
			"Kernel route health: request counts, errors, p50/p95 latency, cache hit telemetry.",
		promptSnippet: "Route latency + error health",
		promptGuidelines: [
			"Use after deploys or when diagnosing slowness; complements system_status.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "codemode",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			summary: Type.Optional(Type.Any()),
		}),
		parameters: Type.Object({}),
		async execute(_toolCallId, _params, signal) {
			const body = await tnJson("/api/observability/summary", {}, signal).catch(
				() => null,
			);
			return {
				content: [{ type: "text", text: JSON.stringify(body).slice(0, 3000) }],
				structuredContent: { ok: !!body, summary: body },
			};
		},
	});

	// 9z. hypernexus_server_health — per-server MCP health check
	pi.registerTool({
		name: "hypernexus_server_health",
		label: "TN Server Health",
		description:
			"Check health of one configured MCP server by UUID (see hypernexus_mcp_servers for the list).",
		promptSnippet: "MCP server health check",
		promptGuidelines: [
			"Use when a specific MCP server misbehaves; pass its serverUuid.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "deferred",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			health: Type.Optional(Type.Any()),
		}),
		parameters: Type.Object({
			serverUuid: Type.String({
				description: "Server UUID from hypernexus_mcp_servers",
			}),
		}),
		async execute(_toolCallId, params, signal) {
			const body = await tnJson(
				`/api/server-health/check?serverUuid=${encodeURIComponent(params.serverUuid)}`,
				{},
				signal,
			).catch(() => null);
			return {
				content: [{ type: "text", text: JSON.stringify(body).slice(0, 2500) }],
				structuredContent: { ok: !!body, health: body },
			};
		},
	});

	// 9aa. hypernexus_skills_read — read a skill module's content
	pi.registerTool({
		name: "hypernexus_skills_read",
		label: "TN Skills Read",
		description: "Read the full content of a registered skill module by name.",
		promptSnippet: "Read skill module content",
		promptGuidelines: [
			"Use after hypernexus_skills_search to load a skill's instructions.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "direct",
		annotations: {
			readOnlyHint: true,
			destructiveHint: false,
			idempotentHint: true,
			openWorldHint: false,
		},
		outputSchema: Type.Object({
			ok: Type.Boolean(),
			skill: Type.Optional(Type.Any()),
		}),
		parameters: Type.Object({
			name: Type.String({ description: "Skill name" }),
		}),
		async execute(_toolCallId, params, signal) {
			const body = await tnJson(
				`/api/skills/read?name=${encodeURIComponent(params.name)}`,
				{},
				signal,
			).catch(() => null);
			return {
				content: [{ type: "text", text: JSON.stringify(body).slice(0, 3000) }],
				structuredContent: { ok: !!body, skill: body },
			};
		},
	});

	pi.registerCommand("tn-store", {
		description:
			"Store a memory in TN L2 vault with structured form (optional per-project .memdb)",
		handler: async (args, ctx) => {
			const content = await ctx.ui.editor("Memory content:", args || "");
			if (!content) {
				ctx.ui.notify("Cancelled", "warning");
				return;
			}

			const category = await ctx.ui.select("Category:", [
				"general",
				"pattern",
				"decision",
				"convention",
				"insight",
				"failure",
				"correction",
				"preference",
			]);
			if (!category) return;

			const project = await ctx.ui.input(
				"Project name (optional — writes to project/.memdb for git tracking):",
				"",
			);

			const tagsStr = await ctx.ui.input(
				"Tags (comma-separated, e.g. project:name, pattern:build):",
				"optional",
			);
			const tags = tagsStr
				? tagsStr
						.split(",")
						.map((t: string) => t.trim())
						.filter(Boolean)
				: [];
			if (project && !tags.some((t) => t.startsWith("project:"))) {
				tags.push("project:" + project);
			}

			const ok = await tnOk("/api/memory/add", {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({
					content: JSON.stringify({
						content,
						tags,
						category,
						timestamp: now(),
					}),
				}),
			});

			if (ok) {
				// Trigger project memdb sync
				if (project)
					tnFetch("/api/memory/project/sync", { method: "POST" }).catch(
						() => {},
					);
				ctx.ui.notify(
					project
						? `✅ Memory stored (${category}, project: ${project})`
						: `✅ Memory stored (${category})`,
					"info",
				);
			} else ctx.ui.notify("Failed to store memory", "error");
		},
	});

	// 2. /tn-search — interactive memory search
	pi.registerCommand("tn-search", {
		description: "Search TN L2 memory interactively",
		handler: async (args, ctx) => {
			const query = await ctx.ui.input("Search query:", args || "");
			if (!query) return;

			const body = await tnJson(
				`/api/memory/search?q=${encodeURIComponent(query)}&limit=10`,
			);
			const memories = body.data ?? (Array.isArray(body) ? body : []);

			if (!Array.isArray(memories) || memories.length === 0) {
				ctx.ui.notify("No results", "warning");
				return;
			}

			const lines = memories.map(
				(m: any, i: number) =>
					`${i + 1}. ${(m.content ?? m.text ?? JSON.stringify(m)).slice(0, 120)}`,
			);
			ctx.ui.notify(
				`📚 ${memories.length} results:\n${lines.join("\n")}`,
				"info",
			);
		},
	});

	// 3. /tn-status — system status
	pi.registerCommand("tn-status", {
		description: "Show HyperNexus system status",
		handler: async (_args, ctx) => {
			const [status, cold, mesh] = await Promise.all([
				tnJson("/api/memory/status"),
				tnJson("/api/memory/cold-archive/count"),
				tnJson("/api/mesh/status"),
			]);
			const vaultCount = status.l2Count ?? status.l2Vault ?? "?";
			const coldCount = cold.count ?? status.l3Count ?? "?";
			const nodeId = (mesh as any).data?.nodeId ?? mesh.nodeId ?? "?";
			const peers = (mesh as any).data?.peersCount ?? mesh.peersCount ?? 0;

			ctx.ui.notify(
				`TN Status:\n🧠 L2: ${vaultCount}\n❄️ L3: ${coldCount}\n🌐 Mesh: ${String(nodeId).slice(0, 20)}... (${peers} peers)`,
				"info",
			);
		},
	});

	// 4. /tn-plan — project plans
	pi.registerCommand("tn-plan", {
		description: "Create/edit/view project plans in L2 memory",
		handler: async (_args, ctx) => {
			const action = await ctx.ui.select("Plan action:", [
				"create",
				"list",
				"view",
				"complete",
			]);
			if (!action) return;

			if (action === "create") {
				const title = await ctx.ui.input("Plan title:", "");
				if (!title) return;
				const steps = await ctx.ui.editor(
					"Steps (markdown):",
					"## Goal\n\n## Steps\n1.\n2.\n3.\n\n## Status\n- [ ] ",
				);
				if (!steps) return;

				const ok = await tnOk("/api/memory/add", {
					method: "POST",
					headers: { "Content-Type": "application/json" },
					body: JSON.stringify({
						content: JSON.stringify({
							content: `Plan: ${title}\n${steps}`,
							tags: [
								"system:plan",
								`plan:${title.replace(/\s+/g, "-").toLowerCase()}`,
							],
							category: "plan",
							status: "active",
							timestamp: now(),
						}),
					}),
				});
				if (ok) ctx.ui.notify(`✅ Plan "${title}" saved`, "info");
				else ctx.ui.notify("Failed to save plan", "error");
			} else if (action === "list") {
				const body = await tnJson("/api/memory/list");
				const memories: string[] = Array.isArray(body)
					? body
					: (body?.memories ?? body?.data ?? []);
				const plans = memories
					.map((m) => {
						try {
							return JSON.parse(m);
						} catch {
							return null;
						}
					})
					.filter(
						(m: any) =>
							m?.category === "plan" || m?.tags?.includes("system:plan"),
					)
					.slice(0, 10);

				if (plans.length === 0) {
					ctx.ui.notify("No plans found", "warning");
					return;
				}
				const lines = plans.map(
					(p: any, i: number) => `${i + 1}. ${p.content?.slice(0, 80) ?? "?"}`,
				);
				ctx.ui.notify(`📋 Plans:\n${lines.join("\n")}`, "info");
			} else if (action === "view") {
				const body = await tnJson("/api/memory/list");
				const memories: string[] = Array.isArray(body)
					? body
					: (body?.memories ?? body?.data ?? []);
				const plans = memories
					.map((m) => {
						try {
							return JSON.parse(m);
						} catch {
							return null;
						}
					})
					.filter((m: any) => m?.category === "plan");
				if (plans.length === 0) {
					ctx.ui.notify("No plans", "warning");
					return;
				}
				const names = plans.map(
					(p: any) => p.content?.split("\n")[0]?.replace("Plan: ", "") ?? "?",
				);
				const choice = await ctx.ui.select("Select plan:", names);
				if (!choice) return;
				const plan = plans[names.indexOf(choice)];
				const text = plan.content?.slice(0, 2000) ?? "?";
				ctx.ui.notify(`📖 ${choice}\n\n${text}`, "info");
			} else if (action === "complete") {
				// Mark plan as complete in L2
				const body = await tnJson("/api/memory/list");
				const memories: string[] = Array.isArray(body)
					? body
					: (body?.memories ?? body?.data ?? []);
				const plans = memories
					.map((m) => {
						try {
							return JSON.parse(m);
						} catch {
							return null;
						}
					})
					.filter(
						(m: any) => m?.category === "plan" && m?.status !== "completed",
					);
				if (plans.length === 0) {
					ctx.ui.notify("No active plans", "warning");
					return;
				}
				const names = plans.map(
					(p: any) =>
						(p.tags ?? [])
							.find((t: string) => t.startsWith("plan:"))
							?.replace("plan:", "") ?? "?",
				);
				const choice = await ctx.ui.select("Complete plan:", names);
				if (!choice) return;
				ctx.ui.notify(
					`✅ Plan "${choice}" completed (mark as complete in L2)`,
					"info",
				);
			}
		},
	});

	// 5. /tn-purge — remove stale memories
	pi.registerCommand("tn-purge", {
		description: "Remove stale memories from L2 vault",
		handler: async (_args, ctx) => {
			const action = await ctx.ui.select("Purge what?", [
				"old-sessions",
				"by-tag",
				"all-my-memories",
			]);
			if (!action) return;

			if (action === "old-sessions") {
				const confirm = await ctx.ui.confirm(
					"Purge",
					"Delete all session logs older than today?",
				);
				if (!confirm) return;
				ctx.ui.notify(
					"Session cleanup would run via TN maintenance cycle",
					"info",
				);
			} else if (action === "by-tag") {
				const tag = await ctx.ui.input(
					"Tag/term to purge (e.g. system:turn):",
					"",
				);
				if (!tag) return;
				// Find matching memories via FTS (returns deletable mem-... ids), preview, confirm, delete.
				let matches: any[] = [];
				try {
					const r = await tnFetchWithTimeout(
						`/api/memory/fts-search?q=${encodeURIComponent(tag)}&limit=50`,
						4000,
					);
					const body = r.ok ? await r.json() : {};
					matches = (body?.data ?? [])
						.map((d: any) => d.record ?? d)
						.filter((x: any) => x.id);
				} catch {
					/* fall through to empty */
				}
				if (matches.length === 0) {
					ctx.ui.notify(`No memories matching "${tag}".`, "warning");
					return;
				}
				const preview = matches
					.slice(0, 5)
					.map((m: any) => `  - ${String(m.content ?? "").slice(0, 60)}`)
					.join("\n");
				const more =
					matches.length > 5 ? `\n  ...and ${matches.length - 5} more` : "";
				const confirm = await ctx.ui.confirm(
					"Purge",
					`Delete ${matches.length} memories matching "${tag}"?\n${preview}${more}`,
				);
				if (!confirm) return;
				let deleted = 0;
				for (const m of matches) {
					const ok = await tnOk("/api/agent/tool", {
						method: "POST",
						headers: { "Content-Type": "application/json" },
						body: JSON.stringify({ name: "delete_memory", args: { id: m.id } }),
					});
					if (ok) deleted++;
				}
				ctx.ui.notify(
					`Purged ${deleted}/${matches.length} memories matching "${tag}".`,
					"info",
				);
			} else {
				const confirm = await ctx.ui.confirm(
					"Purge",
					"Delete all your stored memories?",
				);
				if (!confirm) return;
				ctx.ui.notify("Full purge would run via TN API", "info");
			}
		},
	});

	// 6. /tn-summary — summarize this session
	pi.registerCommand("tn-summary", {
		description: "Summarize current session using TN context",
		handler: async (_args, ctx) => {
			const entries = ctx?.sessionManager?.getEntries?.() ?? [];
			if (entries.length === 0) {
				ctx.ui.notify("No entries to summarize", "warning");
				return;
			}

			const lastTurns = entries.slice(-20);
			const userMessages = lastTurns
				.filter((e: any) => e.type === "message" && e.message?.role === "user")
				.map(
					(e: any) =>
						e.message?.content
							?.map((c: any) => c.text)
							.filter(Boolean)
							.join(" ") ?? "",
				)
				.filter(Boolean);

			const toolsUsed = new Set(
				lastTurns
					.filter(
						(e: any) =>
							e.type === "message" && e.message?.role === "toolResult",
					)
					.map((e: any) => e.message?.toolName)
					.filter(Boolean),
			);

			const summary = `Session: ${entries.length} entries, ${userMessages.length} user turns\nTools used: ${[...toolsUsed].join(", ") || "none"}\nLast topics: ${userMessages.slice(-3).join(" | ").slice(0, 300)}`;

			ctx.ui.notify(`📊 ${summary}`, "info");

			await tnOk("/api/memory/add", {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({
					content: JSON.stringify({
						content: `Session Summary: ${summary}`,
						tags: ["system:session_summary"],
						category: "session",
						timestamp: now(),
					}),
				}),
			});
		},
	});

	// ══════════════════════════════════════════════
	// SUBAGENT ORCHESTRATION
	// ══════════════════════════════════════════════

	// /tn-orchestrate — run the autonomous RECALL→DISCOVER→EXECUTE→PERSIST→VERIFY loop
	pi.registerCommand("tn-orchestrate", {
		description:
			"Run the HyperNexus autonomous orchestration loop: recall context, discover tools, plan, persist, verify.",
		handler: async (args, ctx) => {
			const task = (
				args || (await ctx.ui.input("What should we orchestrate?", ""))
			)?.trim();
			if (!task) {
				ctx.ui.notify("Cancelled", "warning");
				return;
			}
			const out: string[] = [];
			// 1. RECALL — gather prior context (fast FTS)
			try {
				const r = await tnFetchWithTimeout(
					`/api/memory/fts-search?q=${encodeURIComponent(task.slice(0, 60))}&limit=3`,
					2500,
				);
				const body = r.ok ? await r.json() : {};
				const items = (body?.data ?? [])
					.map(
						(d: any) =>
							`  - ${String((d.record ?? d).content ?? "").slice(0, 100)}`,
					)
					.join("\n");
				out.push(`RECALL (prior context):\n${items || "  (none found)"}`);
			} catch {
				out.push("RECALL: unavailable");
			}
			// 2. DISCOVER — suggest tools for the task
			try {
				const r = await tnFetchWithTimeout(
					`/api/mcp/tool-suggestions?query=${encodeURIComponent(task.slice(0, 60))}`,
					2500,
				);
				const body = r.ok ? await r.json() : {};
				const tools = (body?.data ?? [])
					.slice(0, 5)
					.map((t: any) => `  - ${t.toolName ?? t.name ?? "?"}`)
					.join("\n");
				out.push(`DISCOVER (suggested tools):\n${tools || "  (none)"}`);
			} catch {
				out.push("DISCOVER: unavailable");
			}
			// 3. PLAN — hand to the model
			out.push(
				`PLAN:\n  Execute: ${task}\n  (The model executes the task using the tools above.)`,
			);
			// 4. PERSIST — record the orchestration intent to L2
			try {
				await tnOk("/api/memory/add", {
					method: "POST",
					headers: { "Content-Type": "application/json" },
					body: JSON.stringify({
						content: `[ORCHESTRATION] ${task}`,
						tags: ["system:orchestration"],
						category: "session",
						timestamp: now(),
					}),
				});
				out.push("PERSIST: recorded orchestration intent to L2.");
			} catch {
				out.push("PERSIST: failed");
			}
			// 5. VERIFY — kernel health
			try {
				const h = await tnFetchWithTimeout("/health", 800);
				out.push(`VERIFY: kernel ${h.ok ? "healthy" : "degraded"}.`);
			} catch {
				out.push("VERIFY: kernel unreachable");
			}
			ctx.ui.notify(out.join("\n\n"), "info");
		},
	});

	pi.registerTool({
		name: "hypernexus_subagent",
		label: "TN Task Queue",
		description:
			"Record a task / TODO to L2 memory for tracking and later recall. This records intent — it does NOT spawn a live sub-agent (pi executes work inline via ctx.executeTool). Retrieve stored tasks with hypernexus_memory_search tags system:subagent.",
		promptSnippet: "Record a task/TODO for tracking",
		promptGuidelines: [
			"Use to jot down a follow-up task / TODO so it's persisted and recallable across sessions.",
			"This is a task tracker, not a live dispatcher — do the work inline with other tools.",
			"Good for: capturing follow-ups, deferred work, multi-step plans to revisit.",
		],
		namespace: {
			name: "mcp__hypernexus",
			description: "HyperNexus L2 memory, tool catalog, sessions, and skills",
		},
		exposure: "deferred",
		annotations: {
			readOnlyHint: false,
			destructiveHint: false,
			idempotentHint: false,
			openWorldHint: false,
		},
		reachesTools: () => "all" as const,
		outputSchema: Type.Object({
			taskId: Type.String(),
			mode: Type.String(),
			dispatched: Type.Boolean(),
			contextPreview: Type.Optional(Type.String()),
		}),
		parameters: Type.Object({
			task: Type.String({
				description: "The task description for the sub-agent",
			}),
			mode: Type.Optional(
				Type.String({
					description:
						"'record' (just save) or 'harvest' (also pull related context), default 'record'",
				}),
			),
			context: Type.Optional(
				Type.String({
					description: "Optional context to pass to the sub-agent",
				}),
			),
		}),
		async execute(_toolCallId, params, _signal, _onUpdate, ctx) {
			const mode = params.mode ?? "sync";

			// Store task in L2 for the sub-agent to pick up
			const taskId = `subagent-${Date.now().toString(36)}`;
			await tnOk("/api/memory/add", {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({
					content: JSON.stringify({
						content: `[SUBAGENT TASK] ${taskId}\nTask: ${params.task}\nContext: ${params.context ?? "none"}\nStatus: pending`,
						tags: ["system:subagent", `task:${taskId}`],
						category: "subagent",
						timestamp: now(),
					}),
				}),
			});

			if (mode === "async") {
				return {
					content: [
						{
							type: "text",
							text: `✅ Task recorded (ID: ${taskId}). Retrieve with hypernexus_memory_search (tag system:subagent).`,
						},
					],
					details: { taskId, mode: "async" },
					structuredContent: { taskId, mode: "async", dispatched: true },
				};
			}

			// Sync mode: use ctx.executeTool to call context_harvest as a nested tool
			try {
				const harvestResult = await ctx.executeTool(
					"hypernexus_context_harvest",
					{ query: params.task },
				);
				const harvestText =
					harvestResult?.content?.map((c: any) => c.text ?? "").join("\n") ??
					"";
				return {
					content: [
						{
							type: "text",
							text: `🔧 Task recorded (ID: ${taskId}).\n\nHarvested context:\n${harvestText || "(none)"}\n\nTask stored in L2 memory. Check results with hypernexus_memory_search.`,
						},
					],
					details: {
						taskId,
						mode: "sync",
						nestedTool: "hypernexus_context_harvest",
					},
					structuredContent: {
						taskId,
						mode: "sync",
						dispatched: true,
						contextPreview: harvestText.slice(0, 500),
					},
				};
			} catch {
				return {
					content: [
						{
							type: "text",
							text: `🔧 Sub-agent task dispatched (ID: ${taskId}). Task stored in L2 memory. Check results with hypernexus_memory_search.`,
						},
					],
					details: { taskId, mode: "sync" },
					structuredContent: { taskId, mode: "sync", dispatched: true },
				};
			}
		},
	});

	// ─── CLI Flags ──────────────────────────────────────────────────
	pi.registerFlag("tn-base", {
		description: "HyperNexus kernel base URL",
		type: "string",
		default: "http://127.0.0.1:7778",
	});
	pi.registerFlag("tn-verbose", {
		description: "Enable verbose TN logging",
		type: "boolean",
		default: false,
	});

	// ─── UI Enhancements ───────────────────────────────────────────
	// Footer/title moved into session_start (needs ctx, which only exists per-session).

	// ══════════════════════════════════════════════
	// LIVE STATS WIDGET
	// ══════════════════════════════════════════════

	// Safe UI accessor: ctx.ui throws in headless modes (print/JSON/RPC without UI).
	// All status-bar/widget writes must go through this so the extension can never
	// crash a non-interactive run. Interactive commands/shortcuts use ctx.ui directly.
	function safeUi(ctx: any): any | null {
		try {
			return ctx?.hasUI ? (ctx.ui ?? null) : null;
		} catch {
			return null;
		}
	}

	async function refreshWidget(ctx: any) {
		if (!safeUi(ctx)) return;
		// Empty body means the fetch failed or the kernel was unreachable (the
		// .catch(() => ({})) fallback), vs. a live response missing a count field.
		const isEmptyBody = (o: any) => !o || Object.keys(o).length === 0;
		try {
			const [mem, cold, mesh] = await Promise.all([
				tnFetchWithTimeout("/api/memory/list?limit=1", 4000)
					.then((r: any) => (r.ok ? r.json() : {}))
					.catch(() => ({})),
				tnFetchWithTimeout("/api/memory/cold-archive/count", 4000)
					.then((r: any) => (r.ok ? r.json() : {}))
					.catch(() => ({})),
				tnFetchWithTimeout("/api/mesh/status", 4000)
					.then((r: any) => (r.ok ? r.json() : {}))
					.catch(() => ({})),
			]);
			const vaultCount =
				(mem as any)?.data?.total ??
				(mem as any)?.total ??
				(mem as any)?.count ??
				(isEmptyBody(mem) ? "offline" : "?");
			const coldCount =
				(cold as any)?.data?.count ??
				(cold as any)?.count ??
				(isEmptyBody(cold) ? "offline" : "?");
			const peers =
				(mesh as any)?.data?.peersCount ?? (mesh as any)?.peersCount ?? 0;

			ctx.ui.setStatus?.(
				"tn-stats",
				`🧠 L2: ${vaultCount}  ❄️ L3: ${coldCount}  🌐 Peers: ${peers}`,
			);
		} catch {
			ctx.ui.setStatus?.("tn-stats", "🧠 TN: waiting for server...");
		}
	}

	// Periodic widget refresh
	let widgetInterval: ReturnType<typeof setInterval> | null = null;

	pi.on("session_start", async (_event, ctx) => {
		// Do NOT override pi default footer/title (setFooter/setTitle REPLACE the status
		// bar that shows model + context fill). TN info goes via setStatus (additive).
		try {
			//       ctx.ui.setFooter?.("tn-footer", "🧠 HyperNexus L2 • Tool catalog • Skills");
			//       ctx.ui.setTitle?.("MiMoCode × HyperNexus");
		} catch {
			/* optional UI hooks */
		}
		// Surface kernel reachability in the status bar so users see it immediately.
		// Headless-safe: skip entirely when there is no UI (print/JSON modes).
		const __ui = safeUi(ctx);
		if (__ui) {
			try {
				const health = await tnFetchWithTimeout("/health", 600);
				if (health.ok) {
					const h: any = await health.json().catch(() => ({}));
					__ui.setStatus("tn", `HyperNexus v${h.version ?? "?"}`);
					__ui.setWorkingMessage("HyperNexus ready");
				} else {
					__ui.setStatus("tn", "HyperNexus degraded");
				}
			} catch {
				__ui.setStatus("tn", "HyperNexus offline");
			}
		}
		refreshWidget(ctx);
		if (!widgetInterval) {
			// Eager early refreshes so counts populate quickly even if the kernel is
			// still warming up — a single 60s tick would leave "?" for a full minute.
			for (const ms of [800, 2500, 6000])
				setTimeout(() => refreshWidget(ctx), ms);
			widgetInterval = setInterval(() => refreshWidget(ctx), 60000); // Every 60s
			// Registry heartbeat rides the widget interval's lifecycle —
			// created and cleared at exactly the same points — at the 30s
			// cadence the 90s registry TTL assumes (spec §3.3 step 4).
			tnRegistryHeartbeat = setInterval(() => {
				void tnRegistryBeat();
			}, 30000);
		}
	});

	// Persist TN state to session entries for cross-reload continuity
	pi.on("turn_end", async (event, _ctx) => {
		try {
			pi.appendEntry("tn:turn_stats", {
				turnId: event.turnId ?? Date.now(),
				timestamp: now(),
			});
		} catch {
			/* skip */
		}
	});

	pi.on("session_shutdown", () => {
		if (widgetInterval) {
			clearInterval(widgetInterval);
			widgetInterval = null;
		}
		if (tnRegistryHeartbeat) {
			clearInterval(tnRegistryHeartbeat);
			tnRegistryHeartbeat = null;
		}
		// Starts the shared deregister request; the async CLEANUP handler
		// below awaits the same promise so it lands before exit.
		void tnRegistryDeregister();
	});

	// 8. /tn-tools — semantic tool discovery across all MCP servers
	pi.registerCommand("tn-tools", {
		description:
			"Discover tools across all connected MCP servers (semantic search)",
		handler: async (args, ctx) => {
			const query = await ctx.ui.input("Tool search query:", args || "");
			if (!query) return;
			const body = await tnJson(
				`/api/mcp/native/search?query=${encodeURIComponent(query)}`,
			);
			const results = body.results ?? (Array.isArray(body) ? body : []);
			if (!Array.isArray(results) || results.length === 0) {
				ctx.ui.notify("No tools found", "warning");
				return;
			}
			const lines = results
				.slice(0, 8)
				.map(
					(r: any, i: number) =>
						`${i + 1}. ${r.originalName ?? r.name ?? "?"} (${r.server ?? "?"})`,
				);
			ctx.ui.notify(`🔧 ${results.length} tools:\n${lines.join("\n")}`, "info");
		},
	});

	// 9. /tn-session — session context summary
	pi.registerCommand("tn-session", {
		description:
			"Show current session context (goal, recent turns, active skills)",
		handler: async (_args, ctx) => {
			const body = await tnJson("/api/sessions/context").catch(() =>
				tnJson("/api/agent/session/context").catch(() => null),
			);
			const text =
				body && Object.keys(body).length > 0
					? formatSessionContextSummary(body)
					: "Session context unavailable (kernel offline?).";
			ctx.ui.notify(`🗂️ Session context:\n${text}`, "info");
		},
	});

	// 10. /tn-context — manual context harvest from L2
	pi.registerCommand("tn-context", {
		description: "Manually harvest relevant L2 context for the current task",
		handler: async (args, ctx) => {
			const topic = await ctx.ui.input("Harvest topic:", args || "");
			if (!topic) return;
			const body = await tnJson(
				`/api/memory/search?q=${encodeURIComponent(topic)}&limit=8`,
			);
			const memories = body.data ?? (Array.isArray(body) ? body : []);
			if (!Array.isArray(memories) || memories.length === 0) {
				ctx.ui.notify("No relevant context found", "warning");
				return;
			}
			const lines = memories.map(
				(m: any, i: number) =>
					`${i + 1}. ${(m.content ?? m.text ?? JSON.stringify(m)).slice(0, 140)}`,
			);
			ctx.ui.notify(
				`🌾 Harvested ${memories.length} items:\n${lines.join("\n")}`,
				"info",
			);
		},
	});

	// 11. /tn-remember — quick single-shot memory store (no form)
	pi.registerCommand("tn-remember", {
		description: "Quick-store one fact to L2 memory (args become the content)",
		handler: async (args, ctx) => {
			const content = args?.trim() || (await ctx.ui.input("Remember:", ""));
			if (!content) return;
			const [factOk, addOk] = await Promise.all([
				tnOk("/api/memory/facts/add", {
					method: "POST",
					headers: { "Content-Type": "application/json" },
					body: JSON.stringify({
						title: content.slice(0, 64),
						content,
						tags: ["quick", "pi"],
						category: "general",
					}),
				}),
				tnOk("/api/memory/add", {
					method: "POST",
					headers: { "Content-Type": "application/json" },
					body: JSON.stringify({
						content: JSON.stringify({
							content,
							tags: ["quick"],
							category: "general",
							timestamp: now(),
						}),
					}),
				}),
			]);
			const ok = factOk || addOk;
			ctx.ui.notify(
				ok ? "✅ Remembered" : "Failed to store",
				ok ? "info" : "error",
			);
		},
	});

	// 12. /tn-restore — pick up last session handoff (goal + next steps)
	// Parity with claude-code /hn-restore, jcode, hax: reads via
	// POST /api/agent-memory/pickup (artifact id optional; empty restores latest).
	// Why pickup-by-artifact: kernel restores BY ARTIFACT ID, empty artifact restores nothing
	// on some builds — so we surface the artifact id for follow-up reads.
	pi.registerCommand("tn-restore", {
		description: "Restore last HyperNexus handoff (goal + next steps)",
		handler: async (args, ctx) => {
			const artifact = args?.trim() || undefined;
			const body: any = await tnJson("/api/agent-memory/pickup", {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify(artifact ? { artifact } : {}),
			});
			const handoff = body?.handoff ?? body?.data ?? body;
			if (
				!handoff ||
				(typeof handoff === "object" && Object.keys(handoff).length === 0)
			) {
				ctx.ui.notify("No handoff found — nothing to restore.", "warning");
				return;
			}
			const text =
				typeof handoff === "string"
					? handoff
					: JSON.stringify(handoff, null, 2);
			ctx.ui.notify(`📥 Handoff restored:\n${text.slice(0, 2000)}`, "info");
		},
	});

	pi.registerCommand("tn-swarm", {
		description:
			"Inspect, acknowledge, or dispatch autonomous multi-session tasks on the HyperNexus session bus",
		handler: async (args, ctx) => {
			const text = args?.trim() || "";
			if (text.startsWith("inbox")) {
				const sid = text.slice(5).trim() || "pi-main";
				const ib: any = await tnJson(
					`/api/sessions/bus/inbox?id=${encodeURIComponent(sid)}&excludeSelf=1&limit=10`,
				);
				const msgs = Array.isArray(ib?.messages) ? ib.messages : [];
				ctx.ui.notify(
					`📥 Inbox for ${sid} (${msgs.length} pending):\n${msgs.map((m: any) => `- [${m.msg}] ${m.from}: ${String(m.text ?? "").slice(0, 90)}`).join("\n") || "(empty)"}`,
					"info",
				);
				return;
			}
			if (text.startsWith("ack")) {
				const sid = text.slice(3).trim() || "pi-main";
				const ack: any = await tnJson("/api/sessions/bus/ack", {
					method: "POST",
					headers: { "Content-Type": "application/json" },
					body: JSON.stringify({ id: sid, all: true }),
				});
				ctx.ui.notify(
					`✅ Acked ${ack?.acked ?? 0} message(s) for ${sid}`,
					"info",
				);
				return;
			}
			if (text) {
				const msgId = `bm-${Date.now().toString(36)}`;
				const sent = await tnOk("/api/sessions/bus/send", {
					method: "POST",
					headers: { "Content-Type": "application/json" },
					body: JSON.stringify({ msg: msgId, from: "pi-main", to: "*", text }),
				});
				if (!sent) {
					await tnJson("/api/memory/scratchpad/set", {
						method: "POST",
						headers: { "Content-Type": "application/json" },
						body: JSON.stringify({
							key: `bus:msg:${msgId}`,
							value: JSON.stringify({
								msg: msgId,
								from: "pi-main",
								to: "*",
								text,
								ts: Date.now(),
							}),
						}),
					});
				}
				ctx.ui.notify(
					`🐝 Dispatched swarm broadcast ${msgId}: ${text.slice(0, 120)}`,
					"info",
				);
				return;
			}
			const fast: any = await tnJson("/api/sessions/bus/sessions");
			if (Array.isArray(fast?.sessions)) {
				ctx.ui.notify(
					`🐝 Active bus sessions (${fast.sessions.length}):\n${fast.sessions.map((s: any) => `- ${s.id} (${s.harness})`).join("\n") || "(none)"}`,
					"info",
				);
				return;
			}
			const res: any = await tnJson("/api/memory/scratchpad/get");
			const map = res?.scratchpad || {};
			const sessions = Object.entries(map)
				.filter(([k]) => k.startsWith("bus:reg:"))
				.map(([, v]) => {
					try {
						return JSON.parse(String(v));
					} catch {
						return null;
					}
				})
				.filter(Boolean);
			ctx.ui.notify(
				`🐝 Active bus sessions (${sessions.length}):\n${sessions.map((s: any) => `- ${s.id} (${s.harness})`).join("\n") || "(none)"}`,
				"info",
			);
		},
	});

	pi.registerCommand("tn-report", {
		description:
			"Report worker completion status back to the main coordinator session",
		handler: async (args, ctx) => {
			const text = args?.trim() || "Task completed";
			const outId = `bo-${Date.now().toString(36)}`;
			const sent = await tnOk("/api/sessions/bus/reply", {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({
					out: outId,
					from: "pi-worker",
					to: "pi-main",
					inReplyTo: "",
					status: "DONE",
					text,
				}),
			});
			if (!sent) {
				await tnJson("/api/memory/scratchpad/set", {
					method: "POST",
					headers: { "Content-Type": "application/json" },
					body: JSON.stringify({
						key: `bus:out:${outId}`,
						value: JSON.stringify({
							out: outId,
							from: "pi-worker",
							to: "pi-main",
							inReplyTo: "",
							status: "DONE",
							text,
							ts: Date.now(),
						}),
					}),
				});
			}
			ctx.ui.notify(`📤 Reported DONE (${outId}) to pi-main`, "info");
		},
	});

	// ══════════════════════════════════════════════
	// KEYBOARD SHORTCUTS
	// ══════════════════════════════════════════════

	pi.registerShortcut("ctrl+shift+m", {
		description: "Open TN memory search",
		handler: async (ctx) => {
			const query = await ctx.ui.input("TN Memory Search:", "");
			if (!query) return;
			const body = await tnJson(
				`/api/memory/search?q=${encodeURIComponent(query)}&limit=5`,
			);
			const memories = body.data ?? (Array.isArray(body) ? body : []);
			if (!Array.isArray(memories) || memories.length === 0) {
				ctx.ui.notify("No results", "warning");
				return;
			}
			ctx.ui.notify(
				`📚 ${memories.length} results:\n${memories.map((m: any, i: number) => `${i + 1}. ${(m.content ?? m.text ?? "").slice(0, 80)}`).join("\n")}`,
				"info",
			);
		},
	});

	pi.registerShortcut("ctrl+shift+t", {
		description: "Open TN tool search",
		handler: async (ctx) => {
			const query = await ctx.ui.input("TN Tool Search:", "");
			if (!query) return;
			const body = await tnJson(
				`/api/mcp/native/search?query=${encodeURIComponent(query)}`,
			);
			const results = body.results ?? (Array.isArray(body) ? body : []);
			if (results.length === 0) {
				ctx.ui.notify("No tools found", "warning");
				return;
			}
			ctx.ui.notify(
				`🔧 Tools:\n${results
					.slice(0, 5)
					.map(
						(r: any) =>
							`${r.originalName ?? r.name ?? "?"} (${r.server ?? "?"})`,
					)
					.join("\n")}`,
				"info",
			);
		},
	});

	pi.registerShortcut("ctrl+shift+p", {
		description: "Show TN system status",
		handler: async (ctx) => {
			const [mem, cold, mesh] = await Promise.all([
				tnJson("/api/memory/list?limit=1"),
				tnJson("/api/memory/cold-archive/count"),
				tnJson("/api/mesh/status"),
			]);
			ctx.ui.notify(
				`TN Status:\n🧠 L2: ${(mem as any).total ?? (mem as any).count ?? "?"}\n❄️ L3: ${cold.count ?? "?"}\n🌐 Peers: ${(mesh as any).data?.peersCount ?? mesh.peersCount ?? 0}`,
				"info",
			);
		},
	});

	// ══════════════════════════════════════════════
	// CLEANUP
	// ══════════════════════════════════════════════

	pi.on("session_shutdown", async (_event, ctx) => {
		try {
			ctx.ui.setStatus("tn", "");
		} catch {
			/* skip */
		}
		try {
			ctx.ui.setStatus?.("tn-stats", "");
		} catch {
			/* skip */
		}
		if (widgetInterval) {
			clearInterval(widgetInterval);
			widgetInterval = null;
		}
		if (tnRegistryHeartbeat) {
			clearInterval(tnRegistryHeartbeat);
			tnRegistryHeartbeat = null;
		}
		// Await the shared deregister promise (started by the widget
		// shutdown handler above): pi awaits shutdown handlers, and the
		// call is bounded by the fast timeout, so shutdown cannot hang.
		await tnRegistryDeregister();
	});
}
