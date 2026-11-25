#!/usr/bin/env node
/**
 * session-bus.mjs -- HyperNexus cross-session bus (all harnesses/threads).
 * ======================================================================
 * Generalizes the codex-gui swarm bus (addons/codex-gui/swarm.mjs) to every
 * session and thread, whatever harness it runs in. Transport is kernel
 * memory facts (the control plane that works today; native cross-session
 * execution /api/agent/orchestrate is still 404 and supervisor sessions are
 * kernel-owned, so external sessions meet here instead).
 *
 *   node session-bus.mjs register --id <session-id> --harness <name> [--thread <id>] [--transport bus|cdp|supervisor|transcript]
 *   node session-bus.mjs sessions
 *   node session-bus.mjs send --from <id> --to <id|*> --text "..."
 *   node session-bus.mjs inbox --id <session-id>
 *   node session-bus.mjs reply --from <id> --to <id> --in-reply-to <msg-id> --text "..." [--status DONE|BLOCKED|INFO]
 *   node session-bus.mjs thread --id <session-id>
 *
 * INPUT  = a [bus-msg] fact addressed to a session (its inbox).
 * OUTPUT = a [bus-out] fact a session posts back (replies thread by msg id).
 * Facts are append-only; a reply supersedes its message in inbox views.
 * Web threads (muse.ai / Gemini) do not poll: drive them directly with
 * addons/shared/cdp-bridge.mjs, then mirror the exchange here with send/reply
 * so every other session can read it.
 *
 * Env: HYPERNEXUS_URL (default http://127.0.0.1:7778), HN_TIMEOUT_MS (45000).
 * Node stdlib only. JSON on stdout; errors to stderr with exit 1.
 * This driver defines no shell tool names or descriptions (Meta 403 guard).
 */
// Ensure loopback sidecars (:7778, :7779, :9222) bypass ambient HTTP_PROXY in sandboxed shells.
for (const _k of ["NO_PROXY", "no_proxy"]) {
  const _cur = process.env[_k] || "";
  const _need = ["127.0.0.1", "localhost", "::1"].filter((h) => !_cur.includes(h));
  if (_need.length) process.env[_k] = _cur ? `${_cur},${_need.join(",")}` : _need.join(",");
}

const BASE = (process.env.HYPERNEXUS_URL || "http://127.0.0.1:7778").replace(/\/$/, "");
const TIMEOUT = Number(process.env.HN_TIMEOUT_MS || 45000);
const TAGS = ["session-bus"];
// Default transport is the kernel scratchpad (SQLite, ~50ms writes).
// Memory-facts writes rewrite the whole 24MB memories.json per write
// (minutes under load); keep them as an opt-in durable archive transport.
const VIA = (process.env.HN_BUS_VIA || "scratch").toLowerCase();

function usage() {
  return [
    "usage:",
    "  node session-bus.mjs register --id <session-id> --harness <name> [--thread <id>] [--transport <kind>]",
    "  node session-bus.mjs sessions [--fresh H]",
    "  node session-bus.mjs send --from <id> --to <id|*> --text \"...\"",
    "  node session-bus.mjs inbox --id <session-id> [--limit <n>] [--since <ms|1h|24h>] [--exclude-self]",
    "  node session-bus.mjs reply --from <id> --to <id> --in-reply-to <msg-id> --text \"...\" [--status DONE|BLOCKED|INFO]",
    "  node session-bus.mjs ack --id <session-id> [--msg <msg-id> | --all] [--since <ms|1h|24h>] [--exclude-self]",
    "  node session-bus.mjs thread --id <session-id> [--limit <n>] [--since <ms|1h|24h>]",
    "  node session-bus.mjs watch --id <session-id> [--interval ms] [--ack] [--once]",
  ].join("\n");
}
function parseSinceMs(raw) {
  if (!raw) return 0;
  const s = String(raw).trim();
  if (!s) return 0;
  if (/^\d+$/.test(s)) {
    const n = Number(s);
    return n < 1e11 ? n * 1000 : n;
  }
  const m = /^(\d+(?:\.\d+)?)(ms|s|m|h|d)$/i.exec(s);
  if (m) {
    const n = Number(m[1]);
    const u = m[2].toLowerCase();
    const mult = u === "ms" ? 1 : u === "s" ? 1000 : u === "m" ? 60000 : u === "h" ? 3600000 : 86400000;
    return Date.now() - Math.round(n * mult);
  }
  const parsed = Date.parse(s);
  return Number.isFinite(parsed) ? parsed : 0;
}
function fail(msg) { process.stderr.write(`[session-bus] FAIL: ${msg}\n`); process.exit(1); }
function out(obj) { process.stdout.write(JSON.stringify(obj, null, 2) + "\n"); }
function opt(name) {
  const i = process.argv.indexOf(name);
  return i >= 0 && process.argv[i + 1] && !process.argv[i + 1].startsWith("--") ? process.argv[i + 1] : null;
}
async function req(method, path, body, timeoutMs) {
  const ctrl = new AbortController();
  const t = setTimeout(() => ctrl.abort(), timeoutMs || TIMEOUT);
  try {
    const r = await fetch(BASE + path, {
      method, signal: ctrl.signal,
      headers: { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    const text = await r.text();
    let data = null;
    try { data = JSON.parse(text); } catch { data = { raw: text.slice(0, 500) }; }
    return { status: r.status, data };
  } catch (e) {
    return { status: 0, data: { error: `kernel unreachable: ${e.message}` } };
  } finally { clearTimeout(t); }
}
function itemsOf(payload) {
  if (!payload || typeof payload !== "object") return [];
  // Kernel search replies are {success, data: [...]}; req() wraps that body
  // in {status, data}, so the array can sit at payload.data or .data.data.
  const d = payload.data !== undefined ? payload.data : payload;
  if (Array.isArray(d)) return d;
  for (const k of ["data", "results", "facts", "memories", "items", "hits"]) {
    if (Array.isArray(d?.[k])) return d[k];
  }
  return [];
}
function strOf(f, keys) {
  for (const k of keys) {
    const v = f?.[k];
    if (typeof v === "string" && v) return v;
  }
  return "";
}
const titleOf = (f) => strOf(f, ["title", "name"]) || (typeof f?.metadata?.title === "string" ? f.metadata.title : "");
const bodyOf = (f) => strOf(f, ["content", "text", "snippet"]);
const isRegister = (f) => titleOf(f).startsWith("[session-bus] register");
const isMsg = (f) => titleOf(f).startsWith("[bus-msg]");
const isOut = (f) => titleOf(f).startsWith("[bus-out]");
function msgIdOf(f) {
  const m = /^\[(?:bus-msg|bus-out)\]\s+(\S+)/.exec(titleOf(f));
  return m ? m[1] : null;
}
function fieldOf(f, name) {
  const m = new RegExp(`^${name}:\\s*(.*)$`, "m").exec(bodyOf(f));
  return m ? m[1].trim() : "";
}
async function recentScan(prefix) {
  // Fast read path: /api/agent-memory/recent answers in seconds even when
  // semantic /api/memory/search takes 90s+ (it scores the whole 31k store).
  // Bus facts are recent by construction; scan the newest HN_RECENT_LIMIT
  // records and filter by title prefix client-side.
  const limit = Number(process.env.HN_RECENT_LIMIT || 1000);
  const r = await req("GET", "/api/agent-memory/recent?limit=" + limit, undefined, 60000);
  if (r.status !== 200) return [];
  return itemsOf(r).filter((f) => titleOf(f).startsWith(prefix));
}
async function search(q, limit) {
  const scanned = await recentScan(q);
  if (scanned.length) return scanned;
  let last = null;
  for (let n = 0; n < 3; n++) {
    const r = await req("GET", "/api/memory/search?q=" + encodeURIComponent(q) + "&limit=" + (limit || 50));
    if (r.status === 200) return itemsOf(r);
    last = r;
    await new Promise((s) => setTimeout(s, 2000 * (n + 1)));
  }
  fail("memory search failed after 3 tries (HTTP " + last.status + "): " + JSON.stringify(last.data).slice(0, 200));
}
async function factLanded(token, kindQuery) {
  // A timed-out write often still lands: the kernel rewrites the whole
  // memories.json per write, which can take minutes on a saturated box.
  // Verify before retrying (avoids duplicates) or failing. Search by the
  // kind phrase and scan titles for the token: a bare hyphenated id token
  // rarely matches kernel keyword search on its own.
  for (let n = 0; n < 10; n++) {
    const hits = await recentScan(kindQuery);
    if (hits.some((f) => titleOf(f).includes(token))) return true;
    await new Promise((s) => setTimeout(s, 20000));
  }
  return false;
}
async function storeFact(body, what, verifyToken, kindQuery) {
  let last = null;
  for (let n = 0; n < 2; n++) {
    const r = await req("POST", "/api/memory/facts/add", body);
    if (r.status === 200 || r.status === 201) return r;
    last = r;
    if (verifyToken && (await factLanded(verifyToken, kindQuery || body.title || ""))) return { status: 200, data: { verified: "landed-after-timeout" } };
    await new Promise((s) => setTimeout(s, 3000));
  }
  fail(what + " store failed after 2 tries (HTTP " + last.status + "): " + JSON.stringify(last.data).slice(0, 200));
}

// ---- scratch transport: one key per record, one GET scans the map ----
async function scratchSet(key, obj) {
  const r = await req("POST", "/api/memory/scratchpad/set", { key, value: JSON.stringify(obj) }, 30000);
  if (r.status !== 200) fail("scratchpad set failed (HTTP " + r.status + "): " + JSON.stringify(r.data).slice(0, 200));
}
async function scratchMap() {
  const r = await req("GET", "/api/memory/scratchpad/get", undefined, 30000);
  if (r.status !== 200) throw new Error("scratchpad get failed (HTTP " + r.status + ")");
  return r.data?.scratchpad || {};
}
async function busFast(method, subpath, body) {
  try {
    const r = await req(method, "/api/sessions/bus/" + subpath, body, 10000);
    if (r.status === 200 && r.data?.ok) return r.data;
    return null;
  } catch {
    return null;
  }
}
function scratchRecords(map, prefix) {
  const rows = [];
  for (const [k, v] of Object.entries(map)) {
    if (!k.startsWith(prefix)) continue;
    try { rows.push(JSON.parse(v)); } catch { /* foreign value, skip */ }
  }
  return rows;
}
async function cmdRegister() {
  const id = opt("--id");
  const harness = opt("--harness");
  if (!id) fail("register needs --id <session-id>");
  if (!harness) fail("register needs --harness <name>");
  if (VIA !== "facts") {
    const fast = await busFast("POST", "register", {
      id, harness, thread: opt("--thread") || id, transport: opt("--transport") || "bus",
    });
    if (fast) {
      out(fast);
      return;
    }
    await scratchSet("bus:reg:" + id, { id, harness, thread: opt("--thread") || id, transport: opt("--transport") || "bus", ts: Date.now() });
    out({ ok: true, registered: id, harness, via: "scratch" });
    return;
  }
  const content = [
    `session: ${id}`, `harness: ${harness}`,
    `thread: ${opt("--thread") || id}`, `transport: ${opt("--transport") || "bus"}`,
  ].join("\n");
  await storeFact({
    title: `[session-bus] register ${id}`, content,
    tags: [...TAGS, "session-register"], category: "session-register",
  }, "register", id, "[session-bus] register");
  out({ ok: true, registered: id, harness });
}
function presentSessions(sessions, via) {
  // --fresh H: only sessions registered within the last H hours; adds ageH, newest first.
  const freshH = parseFloat(opt("--fresh") || "");
  const now = Date.now();
  let list = sessions.map((s) => ({
    ...s,
    ageH: s.ts ? Math.round(((now - s.ts) / 3600000) * 10) / 10 : null,
  }));
  list.sort((a, b) => (b.ts || 0) - (a.ts || 0));
  if (Number.isFinite(freshH)) list = list.filter((s) => s.ageH !== null && s.ageH <= freshH);
  out({ ok: true, count: list.length, sessions: list, ...(via ? { via } : {}) });
}
async function cmdSessions() {
  if (VIA !== "facts") {
    const fast = await busFast("GET", "sessions");
    if (fast) {
      if (Array.isArray(fast.sessions)) presentSessions(fast.sessions, fast.via);
      else out(fast);
      return;
    }
    const sessions = scratchRecords(await scratchMap(), "bus:reg:");
    presentSessions(sessions, "scratch");
    return;
  }
  const regs = (await search("[session-bus] register", 50)).filter(isRegister);
  const seen = new Map();
  for (const f of regs) {
    const id = fieldOf(f, "session") || titleOf(f).replace("[session-bus] register ", "").trim();
    if (id && !seen.has(id)) {
      seen.set(id, {
        id, harness: fieldOf(f, "harness"), thread: fieldOf(f, "thread") || id,
        transport: fieldOf(f, "transport") || "bus",
      });
    }
  }
  out({ ok: true, count: seen.size, sessions: [...seen.values()] });
}
async function cmdSend() {
  const from = opt("--from");
  const to = opt("--to");
  const text = opt("--text");
  if (!from) fail("send needs --from <id>");
  if (!to) fail("send needs --to <id|*>");
  if (!text) fail("send needs --text \"...\"");
  const msgId = "bm-" + Date.now().toString(36);
  if (VIA !== "facts") {
    const fast = await busFast("POST", "send", { msg: msgId, from, to, text });
    if (fast) {
      out(fast);
      return;
    }
    await scratchSet("bus:msg:" + msgId, { msg: msgId, from, to, text, ts: Date.now() });
    out({ ok: true, msg: msgId, from, to, via: "scratch" });
    return;
  }
  const content = [`from: ${from}`, `to: ${to}`, `msg: ${msgId}`, "", text].join("\n");
  await storeFact({
    title: `[bus-msg] ${msgId} -> ${to}`, content,
    tags: [...TAGS, "bus-msg"], category: "bus-msg",
  }, "send", msgId, "[bus-msg]");
  out({ ok: true, msg: msgId, from, to });
}
async function fetchThread(id) {
  const [msgs, outs] = await Promise.all([search("[bus-msg]", 50), search("[bus-out]", 50)]);
  const mine = (f) => fieldOf(f, "from") === id || fieldOf(f, "to") === id || fieldOf(f, "to") === "*";
  return {
    msgs: msgs.filter(isMsg).filter(mine),
    outs: outs.filter(isOut).filter((f) => fieldOf(f, "from") === id || fieldOf(f, "to") === id),
  };
}
async function cmdInbox() {
  const id = opt("--id");
  if (!id) fail("inbox needs --id <session-id>");
  const limit = Number(opt("--limit") || 0);
  const sinceRaw = opt("--since") || "";
  const excludeSelf = process.argv.includes("--exclude-self");
  if (VIA !== "facts") {
    const qs = new URLSearchParams({ id });
    if (limit > 0) qs.set("limit", String(limit));
    if (sinceRaw) qs.set("since", sinceRaw);
    if (excludeSelf) qs.set("excludeSelf", "1");
    const fast = await busFast("GET", "inbox?" + qs.toString());
    if (fast) {
      out(fast);
      return;
    }
    const sinceMs = parseSinceMs(sinceRaw);
    const map = await scratchMap();
    const outs = scratchRecords(map, "bus:out:");
    const acks = scratchRecords(map, "bus:ack:" + id + ":");
    const repliedAny = new Set(outs.map((o) => o.inReplyTo).filter(Boolean));
    const repliedByMe = new Set(outs.filter((o) => o.from === id).map((o) => o.inReplyTo).filter(Boolean));
    const ackedByMe = new Set(acks.map((a) => a.msg).filter(Boolean));
    let messages = scratchRecords(map, "bus:msg:")
      .filter((m) => (m.to === id || m.to === "*") && (!excludeSelf || m.from !== id) && (!sinceMs || (m.ts || 0) >= sinceMs))
      .filter((m) => !ackedByMe.has(m.msg) && (m.to === "*" ? !repliedByMe.has(m.msg) : !repliedAny.has(m.msg)))
      .sort((a, b) => (a.ts || 0) - (b.ts || 0));
    const totalPending = messages.length;
    if (limit > 0 && messages.length > limit) messages = messages.slice(-limit);
    const resp = { ok: true, id, pending: messages.length, messages, via: "scratch" };
    if (limit > 0 || totalPending !== messages.length) resp.totalPending = totalPending;
    out(resp);
    return;
  }
  const { msgs, outs } = await fetchThread(id);
  const repliedAny = new Set(outs.map((f) => fieldOf(f, "inReplyTo")).filter(Boolean));
  const repliedByMe = new Set(outs.filter((f) => fieldOf(f, "from") === id).map((f) => fieldOf(f, "inReplyTo")).filter(Boolean));
  let pending = msgs.filter((m) => (fieldOf(m, "to") === id || fieldOf(m, "to") === "*") && (!excludeSelf || fieldOf(m, "from") !== id))
    .filter((m) => fieldOf(m, "to") === "*" ? !repliedByMe.has(msgIdOf(m)) : !repliedAny.has(msgIdOf(m)));
  if (limit > 0 && pending.length > limit) pending = pending.slice(-limit);
  out({
    ok: true, id, pending: pending.length,
    messages: pending.map((m) => ({
      msg: msgIdOf(m), from: fieldOf(m, "from"), to: fieldOf(m, "to"),
      text: bodyOf(m).split("\n\n").slice(1).join("\n\n").slice(0, 2000),
    })),
  });
}
async function cmdReply() {
  const from = opt("--from");
  const to = opt("--to");
  const inReplyTo = opt("--in-reply-to");
  const text = opt("--text");
  const status = opt("--status") || "INFO";
  if (!from) fail("reply needs --from <id>");
  if (!to) fail("reply needs --to <id>");
  if (!text) fail("reply needs --text \"...\"");
  if (!["DONE", "BLOCKED", "INFO"].includes(status)) fail("reply --status must be DONE|BLOCKED|INFO");
  const outId = "bo-" + Date.now().toString(36);
  if (VIA !== "facts") {
    const fast = await busFast("POST", "reply", { out: outId, from, to, inReplyTo: inReplyTo || "", status, text });
    if (fast) {
      out(fast);
      return;
    }
    await scratchSet("bus:out:" + outId, { out: outId, from, to, inReplyTo: inReplyTo || "", status, text, ts: Date.now() });
    out({ ok: true, out: outId, from, to, inReplyTo: inReplyTo || null, status, via: "scratch" });
    return;
  }
  const content = [
    `from: ${from}`, `to: ${to}`, `inReplyTo: ${inReplyTo || ""}`, `status: ${status}`, "", text,
  ].join("\n");
  await storeFact({
    title: `[bus-out] ${outId} from ${from}`, content,
    tags: [...TAGS, "bus-out"], category: "bus-out",
  }, "reply", outId, "[bus-out]");
  out({ ok: true, out: outId, from, to, inReplyTo: inReplyTo || null, status });
}
async function cmdAck() {
  const id = opt("--id");
  const msg = opt("--msg") || opt("--in-reply-to");
  const all = process.argv.includes("--all");
  const sinceRaw = opt("--since") || "";
  const excludeSelf = process.argv.includes("--exclude-self");
  if (!id) fail("ack needs --id <session-id>");
  if (!msg && !all) fail("ack needs --msg <msg-id> or --all");
  const fast = await busFast("POST", "ack", { id, msg: msg || "", all, since: sinceRaw, excludeSelf });
  if (fast) {
    out(fast);
    return;
  }
  const targets = [];
  if (msg) targets.push(msg);
  if (all) {
    const sinceMs = parseSinceMs(sinceRaw);
    const map = await scratchMap();
    const outs = scratchRecords(map, "bus:out:");
    const acks = scratchRecords(map, "bus:ack:" + id + ":");
    const repliedAny = new Set(outs.map((o) => o.inReplyTo).filter(Boolean));
    const repliedByMe = new Set(outs.filter((o) => o.from === id).map((o) => o.inReplyTo).filter(Boolean));
    const ackedByMe = new Set(acks.map((a) => a.msg).filter(Boolean));
    for (const m of scratchRecords(map, "bus:msg:")) {
      if ((m.to !== id && m.to !== "*") || (excludeSelf && m.from === id) || (sinceMs && (m.ts || 0) < sinceMs)) continue;
      if (ackedByMe.has(m.msg) || (m.to === "*" ? repliedByMe.has(m.msg) : repliedAny.has(m.msg))) continue;
      if (!targets.includes(m.msg)) targets.push(m.msg);
    }
  }
  const ts = Date.now();
  for (const msgId of targets) {
    await scratchSet("bus:ack:" + id + ":" + msgId, { id, msg: msgId, ts });
  }
  out({ ok: true, id, acked: targets.length, msgs: targets, via: "scratch" });
}
async function cmdThread() {
  const id = opt("--id");
  if (!id) fail("thread needs --id <session-id>");
  const limit = Number(opt("--limit") || 0);
  const sinceRaw = opt("--since") || "";
  if (VIA !== "facts") {
    const qs = new URLSearchParams({ id });
    if (limit > 0) qs.set("limit", String(limit));
    if (sinceRaw) qs.set("since", sinceRaw);
    const fast = await busFast("GET", "thread?" + qs.toString());
    if (fast) {
      out(fast);
      return;
    }
    const sinceMs = parseSinceMs(sinceRaw);
    const map = await scratchMap();
    let rows = [
      ...scratchRecords(map, "bus:msg:").filter((m) => (m.from === id || m.to === id || m.to === "*") && (!sinceMs || (m.ts || 0) >= sinceMs)).map((m) => ({ kind: "in", ...m })),
      ...scratchRecords(map, "bus:out:").filter((o) => (o.from === id || o.to === id) && (!sinceMs || (o.ts || 0) >= sinceMs)).map((o) => ({ kind: "out", ...o })),
    ].sort((a, b) => (a.ts || 0) - (b.ts || 0));
    const totalEntries = rows.length;
    if (limit > 0 && rows.length > limit) rows = rows.slice(-limit);
    const resp = { ok: true, id, entries: rows.length, thread: rows, via: "scratch" };
    if (limit > 0 || totalEntries !== rows.length) resp.totalEntries = totalEntries;
    out(resp);
    return;
  }
  const { msgs, outs } = await fetchThread(id);
  let rows = [
    ...msgs.map((m) => ({ kind: "in", id: msgIdOf(m), from: fieldOf(m, "from"), to: fieldOf(m, "to"), text: bodyOf(m).split("\n\n").slice(1).join("\n\n").slice(0, 500) })),
    ...outs.map((o) => ({ kind: "out", id: msgIdOf(o), from: fieldOf(o, "from"), to: fieldOf(o, "to"), status: fieldOf(o, "status"), inReplyTo: fieldOf(o, "inReplyTo"), text: bodyOf(o).split("\n\n").slice(1).join("\n\n").slice(0, 500) })),
  ];
  if (limit > 0 && rows.length > limit) rows = rows.slice(-limit);
  out({ ok: true, id, entries: rows.length, thread: rows });
}
async function cmdWatch() {
  const id = opt("--id");
  if (!id) fail("watch needs --id <session-id>");
  const interval = Number(opt("--interval") || 5000);
  const ack = process.argv.includes("--ack");
  const once = process.argv.includes("--once");
  const seen = new Set();
  process.stdout.write(JSON.stringify({ ok: true, watching: id, interval, ack }) + "\n");
  for (;;) {
    try {
      let pending;
      const fast = await busFast("GET", "inbox?id=" + encodeURIComponent(id));
      if (fast && Array.isArray(fast.messages)) {
        pending = fast.messages.filter((m) => !seen.has(m.msg));
      } else {
        const map = await scratchMap();
        const outs = scratchRecords(map, "bus:out:");
        const acks = scratchRecords(map, "bus:ack:" + id + ":");
        const repliedAny = new Set(outs.map((o) => o.inReplyTo).filter(Boolean));
        const repliedByMe = new Set(outs.filter((o) => o.from === id).map((o) => o.inReplyTo).filter(Boolean));
        const ackedByMe = new Set(acks.map((a) => a.msg).filter(Boolean));
        pending = scratchRecords(map, "bus:msg:")
          .filter((m) => (m.to === id || m.to === "*") && !seen.has(m.msg) && !ackedByMe.has(m.msg) && (m.to === "*" ? !repliedByMe.has(m.msg) : !repliedAny.has(m.msg)));
      }
      for (const m of pending) {
        seen.add(m.msg);
        process.stdout.write(JSON.stringify({ kind: "in", ...m }) + "\n");
        if (ack && m.to === id) {
          const outId = "bo-" + Date.now().toString(36);
          const fastAck = await busFast("POST", "reply", { out: outId, from: id, to: m.from, inReplyTo: m.msg, status: "INFO", text: "ACK by watcher" });
          if (!fastAck) {
            await scratchSet("bus:out:" + outId, { out: outId, from: id, to: m.from, inReplyTo: m.msg, status: "INFO", text: "ACK by watcher", ts: Date.now() });
          }
          process.stdout.write(JSON.stringify({ kind: "ack", out: outId, inReplyTo: m.msg }) + "\n");
        } else if (ack && m.to === "*") {
          const fastAck = await busFast("POST", "ack", { id, msg: m.msg });
          if (!fastAck) {
            await scratchSet("bus:ack:" + id + ":" + m.msg, { id, msg: m.msg, ts: Date.now() });
          }
          process.stdout.write(JSON.stringify({ kind: "ack", id, inReplyTo: m.msg }) + "\n");
        }
      }
    } catch (e) {
      process.stderr.write(`[session-bus] watch poll failed: ${e.message}\n`);
    }
    if (once) return;
    await new Promise((s) => setTimeout(s, interval));
  }
}
async function main() {
  const cmd = process.argv[2];
  if (cmd === "register") return cmdRegister();
  if (cmd === "sessions") return cmdSessions();
  if (cmd === "send") return cmdSend();
  if (cmd === "inbox") return cmdInbox();
  if (cmd === "reply") return cmdReply();
  if (cmd === "ack") return cmdAck();
  if (cmd === "thread") return cmdThread();
  if (cmd === "watch") return cmdWatch();
  process.stderr.write(usage() + "\n");
  process.exit(cmd === "--help" || cmd === "-h" ? 0 : 1);
}
main().catch((e) => fail(e.message || String(e)));
