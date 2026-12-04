#!/usr/bin/env node
/*
 * meta-muse-key.mjs — CANONICAL minter: mint a Meta Model API key from the
 * pi auth.json identity token. Shared by ALL harnesses (droid, freebuff,
 * codex, jcode, crush, claude-code, muse-code, mini-swe-agent,
 * open-interpreter, opencode); each harness keeps only a thin shim under
 * addons/<harness>/bin/meta-muse-key.mjs that delegates here.
 *
 * Mirrors pi's own Meta OAuth flow (see @earendil-works/pi-ai
 * dist/auth/oauth/meta.js):
 *   1. Read identity token from ~/.pi/agent/auth.json -> meta.refresh
 *   2. POST https://api.meta.ai/muse-code/key with Authorization: Bearer <identity>
 *   3. Print ONLY the minted api_key to stdout.
 *
 * Called as an `apiKeyHelper`, stdout is used as the credential at request
 * time (refreshed on a TTL and after a 401). Nothing secret is logged.
 * pi owns the OAuth session — this helper never renews the identity itself.
 *
 * Usage:
 *   node meta-muse-key.mjs            # prints minted key
 *   node meta-muse-key.mjs --check     # exit 0 if mint works, 1 otherwise
 *   node meta-muse-key.mjs --doctor    # diagnose reauth-vs-mint failures offline-safe;
 *                                     # exit 0 healthy, 2 reauth needed, 1 other error
 *   node meta-muse-key.mjs --help      # usage
 *
 * Env overrides:
 *   META_AUTH_PATH      path to pi auth.json (default ~/.pi/agent/auth.json)
 *   META_KEY_MINT_URL   default https://api.meta.ai/muse-code/key
 *   META_REAUTH_HINT    appended to reauth guidance (lets a harness shim name
 *                       its native login, e.g. jcode's muse-subscription login)
 */

import fs from "node:fs";
import os from "node:os";
import path from "node:path";

// Ensure loopback URLs bypass ambient HTTP_PROXY in sandboxed shells.
for (const _k of ["NO_PROXY", "no_proxy"]) {
  const _cur = process.env[_k] || "";
  const _need = ["127.0.0.1", "localhost", "::1"].filter((h) => !_cur.includes(h));
  if (_need.length) process.env[_k] = _cur ? `${_cur},${_need.join(",")}` : _need.join(",");
}

const EXPLICIT_AUTH_PATH = process.env.META_AUTH_PATH || "";
const PI_AUTH_PATH = path.join(os.homedir(), ".pi", "agent", "auth.json");
const AUTH_PATH = EXPLICIT_AUTH_PATH || PI_AUTH_PATH;
const MINT_URL = process.env.META_KEY_MINT_URL || "https://api.meta.ai/muse-code/key";
const REAUTH_HINT = process.env.META_REAUTH_HINT || "";
const TIMEOUT_MS = 30_000;
const KEY_TTL_MS = 23 * 60 * 60 * 1000;

class ReauthNeeded extends Error {}

function fail(msg) {
  process.stderr.write(`[meta-muse-key] ${msg}\n`);
  process.exit(1);
}

function extractTokenFromStore(data) {
  if (!data || typeof data !== "object") return null;
  const piMeta = data.meta;
  if (piMeta && typeof piMeta === "object") {
    if (typeof piMeta.refresh === "string" && piMeta.refresh.trim()) return piMeta.refresh.trim();
    if (typeof piMeta.access_token === "string" && piMeta.access_token.trim()) return piMeta.access_token.trim();
  }
  const museMeta = data?.providers?.meta;
  if (museMeta && typeof museMeta === "object") {
    if (typeof museMeta.access_token === "string" && museMeta.access_token.trim()) return museMeta.access_token.trim();
    if (typeof museMeta.refresh === "string" && museMeta.refresh.trim()) return museMeta.refresh.trim();
  }
  for (const k of ["identity_token", "access_token", "refresh_token", "refresh", "token"]) {
    if (typeof data[k] === "string" && data[k].trim()) return data[k].trim();
  }
  return null;
}

function readIdentityCandidates() {
  if (EXPLICIT_AUTH_PATH) {
    let raw;
    try {
      raw = fs.readFileSync(AUTH_PATH, "utf8");
    } catch (e) {
      throw new ReauthNeeded(
        `cannot read auth file ${AUTH_PATH}: ${e.message}. Run /login meta in pi first.${REAUTH_HINT}`
      );
    }
    let data;
    try {
      data = JSON.parse(raw);
    } catch {
      throw new ReauthNeeded(`auth file ${AUTH_PATH} is not valid JSON.${REAUTH_HINT}`);
    }
    const token = extractTokenFromStore(data);
    if (!token) {
      throw new ReauthNeeded(
        `no Meta OAuth credential in ${AUTH_PATH} (expected .meta.refresh or .providers.meta.access_token). Run /login meta in pi to sign in.${REAUTH_HINT}`
      );
    }
    return [{ source: "explicit", file: AUTH_PATH, token }];
  }

  const home = os.homedir();
  const stores = [
    { source: "pi", file: PI_AUTH_PATH },
    { source: "muse", file: path.join(home, ".config", "muse", "auth.json") },
    { source: "prime", file: path.join(home, ".prime", "agent", "auth.json") },
    { source: "jcode", file: path.join(home, ".jcode", "muse_subscription.json") },
  ];

  const candidates = [];
  const seen = new Set();
  const errors = [];
  for (const st of stores) {
    let raw;
    try {
      raw = fs.readFileSync(st.file, "utf8");
    } catch {
      continue;
    }
    let data;
    try {
      data = JSON.parse(raw);
    } catch {
      errors.push(`${st.source} (${st.file}): invalid JSON`);
      continue;
    }
    const token = extractTokenFromStore(data);
    if (token && !seen.has(token)) {
      seen.add(token);
      candidates.push({ source: st.source, file: st.file, token });
    }
  }

  if (candidates.length === 0) {
    const suffix = errors.length ? ` (${errors.join("; ")})` : "";
    throw new ReauthNeeded(
      `no Meta OAuth credential found across ~/.pi/agent/auth.json or ~/.config/muse/auth.json${suffix}. Run /login meta in pi or muse auth login first.${REAUTH_HINT}`
    );
  }
  return candidates;
}

function syncPiAuthStore(identityToken, mintedKey, needIdentityHeal) {
  if (EXPLICIT_AUTH_PATH) return;
  try {
    let existing = {};
    if (fs.existsSync(PI_AUTH_PATH)) {
      try {
        const parsed = JSON.parse(fs.readFileSync(PI_AUTH_PATH, "utf8"));
        if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
          existing = parsed;
        }
      } catch {
        // Do not clobber an unparseable user auth.json
        return;
      }
    }
    const cur = existing.meta && typeof existing.meta === "object" ? existing.meta : {};
    const now = Date.now();
    const accessFresh =
      typeof cur.access === "string" &&
      cur.access.length > 0 &&
      typeof cur.expires === "number" &&
      cur.expires > now + 60 * 60 * 1000;
    if (!needIdentityHeal && cur.refresh === identityToken && accessFresh) {
      return;
    }
    existing.meta = {
      ...cur,
      type: "oauth",
      refresh: identityToken,
      access: mintedKey,
      expires: now + KEY_TTL_MS,
    };
    fs.mkdirSync(path.dirname(PI_AUTH_PATH), { recursive: true });
    const tmp = `${PI_AUTH_PATH}.tmp.${process.pid}`;
    fs.writeFileSync(tmp, JSON.stringify(existing, null, 2) + "\n", { encoding: "utf8", mode: 0o600 });
    fs.renameSync(tmp, PI_AUTH_PATH);
  } catch {
    // Non-fatal: minting itself succeeded even if pi cache write is read-only.
  }
}

function readFreshCachedKey() {
  if (EXPLICIT_AUTH_PATH || process.env.META_KEY_MINT_URL || process.env.HN_META_FORCE_MINT === "1" || process.argv.includes("--doctor") || process.argv.includes("--force")) {
    return null;
  }
  try {
    const parsed = JSON.parse(fs.readFileSync(PI_AUTH_PATH, "utf8"));
    const cur = parsed?.meta;
    if (cur && typeof cur.access === "string" && cur.access.length >= 20 && typeof cur.expires === "number" && cur.expires > Date.now() + 2 * 60 * 60 * 1000) {
      return cur.access;
    }
  } catch { /* ignore */ }
  return null;
}

async function mintApiKey(identityToken, signal) {
  const isLoopback = /^https?:\/\/(127\.0\.0\.1|localhost|\[::1\])(?::|\/|$)/i.test(MINT_URL);
  const maxAttempts = isLoopback ? 1 : 3;
  let res;
  for (let attempt = 1; attempt <= maxAttempts; attempt++) {
    try {
      res = await fetch(MINT_URL, {
        method: "POST",
        headers: {
          Accept: "application/json",
          Authorization: `Bearer ${identityToken}`,
          "Content-Type": "application/json",
          "x-api-version": "1.0.0",
        },
        body: "{}",
        signal,
      });
      if (res.status >= 500 && attempt < maxAttempts) {
        await new Promise((r) => setTimeout(r, attempt * 350));
        continue;
      }
      break;
    } catch (e) {
      if (e?.name === "TimeoutError" || e?.name === "AbortError") {
        const t = new Error(`mint request timed out after ${TIMEOUT_MS}ms.`);
        t.code = "TIMEOUT";
        throw t;
      }
      if (attempt < maxAttempts) {
        await new Promise((r) => setTimeout(r, attempt * 350));
        continue;
      }
      const n = new Error(`mint request failed: ${e.message || String(e)}`);
      n.code = "NETWORK";
      throw n;
    }
  }
  let json = null;
  try {
    json = await res.json();
  } catch { /* non-JSON body */ }
  if (res.status === 401 || res.status === 403) {
    throw new ReauthNeeded(
      `Meta session expired (HTTP ${res.status}). Identity tokens are not renewable — run /login meta in pi to sign in again.${REAUTH_HINT}`
    );
  }
  if (!res.ok) {
    const detail = json && typeof json === "object"
      ? ["error_description", "detail", "message", "error"].map((k) => json[k]).find((v) => typeof v === "string" && v.trim())
      : null;
    const err = new Error(`Meta API key mint failed (HTTP ${res.status})${detail ? `: ${detail}` : ""}.`);
    err.code = "MINT_HTTP";
    throw err;
  }
  const apiKey = json?.api_key;
  if (typeof apiKey !== "string" || !apiKey) {
    const actionUrl = typeof json?.action_url === "string" ? json.action_url : null;
    const err = new Error(`Meta did not issue an API key.${actionUrl ? ` Complete setup at ${actionUrl}` : ""}`);
    err.code = "MINT_EMPTY";
    throw err;
  }
  return apiKey;
}

async function mintFromCandidates(candidates) {
  const cached = readFreshCachedKey();
  if (cached) return { apiKey: cached, source: "pi-cache" };
  let lastReauth = null;
  let piFailedOrMissing = !candidates.some((c) => c.source === "pi");
  for (const cand of candidates) {
    try {
      const apiKey = await mintApiKey(cand.token, AbortSignal.timeout(TIMEOUT_MS));
      syncPiAuthStore(cand.token, apiKey, piFailedOrMissing || cand.source !== "pi");
      return { apiKey, source: cand.source };
    } catch (e) {
      if (e instanceof ReauthNeeded) {
        if (cand.source === "pi") piFailedOrMissing = true;
        lastReauth = e;
        continue;
      }
      throw e;
    }
  }
  throw lastReauth || new ReauthNeeded(`Meta session expired across all local OAuth stores.${REAUTH_HINT}`);
}

function reauthAction() {
  return `action: run /login meta in pi (or muse auth login) to reauth, then mint a new key: node addons/shared/bin/meta-muse-key.mjs --check`;
}

if (process.argv.includes("--help")) {
  process.stdout.write(
    `meta-muse-key: mint a Meta Model API key from the local Meta OAuth session (pi / muse / prime / jcode).\n` +
    `  (default)   print minted key to stdout (apiKeyHelper use)\n` +
    `  --check     exit 0 if mint works, 1 otherwise (key hidden)\n` +
    `  --doctor    diagnose: exit 0 healthy, 2 reauth needed, 1 other error\n` +
    `  --help      this text\n`
  );
  process.exit(0);
}

if (process.argv.includes("--doctor")) {
  let candidates;
  try {
    candidates = readIdentityCandidates();
  } catch (e) {
    process.stderr.write(`[meta-muse-key] REAUTH: ${e.message}\n[meta-muse-key] ${reauthAction()}\n`);
    process.exit(2);
  }
  try {
    const { source } = await mintFromCandidates(candidates);
    process.stderr.write(`[meta-muse-key] OK: mint works via ${source} (key hidden).\n`);
  } catch (e) {
    if (e instanceof ReauthNeeded) {
      process.stderr.write(`[meta-muse-key] REAUTH: ${e.message}\n[meta-muse-key] ${reauthAction()}\n`);
      process.exit(2);
    }
    const prefix = e.code === "TIMEOUT" || e.code === "NETWORK" ? "NETWORK" : "MINT-FAILED";
    process.stderr.write(`[meta-muse-key] ${prefix}: ${e.message}\n`);
    process.exit(1);
  }
  process.exit(0);
}

const checkOnly = process.argv.includes("--check");
let candidates;
try {
  candidates = readIdentityCandidates();
} catch (e) {
  fail(e instanceof ReauthNeeded ? e.message : e.message || String(e));
}
try {
  const { apiKey } = await mintFromCandidates(candidates);
  if (checkOnly) {
    process.stderr.write("[meta-muse-key] mint OK (key hidden)\n");
  } else {
    process.stdout.write(apiKey);
  }
} catch (e) {
  if (e instanceof ReauthNeeded) fail(e.message);
  if (e?.name === "TimeoutError" || e?.name === "AbortError" || e.code === "TIMEOUT") {
    fail(`mint request timed out after ${TIMEOUT_MS}ms.`);
  }
  fail(e.message || String(e));
}
