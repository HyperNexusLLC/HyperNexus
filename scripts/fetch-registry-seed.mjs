#!/usr/bin/env node
/**
 * fetch-registry-seed.mjs — manifest-driven registry seed loader.
 *
 * WHY THIS EXISTS
 * ---------------
 * The registry .db files used to be tracked with git-LFS. That was a mistake:
 * SQLite state is mutable runtime data, not source. Re-snapshotting it on every
 * commit produced 218 LFS blobs / ~15GB and eventually blew the GitLab storage
 * quota. The .db-wal and .db-shm entries were outright bugs - SQLite transaction
 * journals, which change on every write, versioned as binary blobs.
 *
 * This script replaces all of that with a downloadable addon pack:
 *   1. read manifest.json   (version, per-file sha256 + size)
 *   2. download only what's missing
 *   3. verify sha256 on every file (corruption/tamper detection)
 *   4. cache locally so repeat runs are free
 *
 * This is the same pattern game engines use for DLC/asset packs. It is not a
 * workaround - it is the correct design for shipping mutable binary state.
 *
 * USAGE
 *   node scripts/fetch-registry-seed.mjs                 # fetch latest
 *   node scripts/fetch-registry-seed.mjs --manifest <url-or-path>
 *   node scripts/fetch-registry-seed.mjs --dest ./data
 *   node scripts/fetch-registry-seed.mjs --verify-only   # no download, just check
 *   node scripts/fetch-registry-seed.mjs --force         # re-download even if cached
 *
 * ALTERNATIVES CONSIDERED
 *   - Keep LFS, raise the quota: fails again as state keeps growing. Rejected.
 *   - Rewrite history to strip LFS: this is exactly the "history reset" that
 *     caused the two-root disaster in the first place. Rejected hard.
 *   - Ship in git normally: 30MB blobs per commit. Rejected.
 *   - Cloudflare R2 + signed URLs: correct once packs outgrow GitHub's 2GB/file.
 *     This script's manifest format already supports that - just change the URL.
 */

import { createHash } from "node:crypto";
import { mkdir, readFile, writeFile, rename } from "node:fs/promises";
import { existsSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { homedir } from "node:os";

// Default manifest. Override with --manifest. Point this at the GitHub Release
// asset URL once the pack is published; a local path works for offline/dev use.
const DEFAULT_MANIFEST =
  "https://github.com/HyperNexusLLC/HyperNexus/releases/download/v1.0.5/manifest.json";

// Where the seed lands. This is runtime state, so it lives OUTSIDE the repo -
// another lesson from the LFS mess: state in the working tree gets committed.
const DEFAULT_DEST = join(homedir(), ".tormentnexus", "registry-seed");

function arg(flag, fallback) {
  const i = process.argv.indexOf(flag);
  return i !== -1 && process.argv[i + 1] ? process.argv[i + 1] : fallback;
}
const has = (f) => process.argv.includes(f);

const manifestSrc = arg("--manifest", DEFAULT_MANIFEST);
const dest = resolve(arg("--dest", DEFAULT_DEST));
const verifyOnly = has("--verify-only");
const force = has("--force");

async function sha256File(path) {
  return new Promise((res, rej) => {
    const h = createHash("sha256");
    import("node:fs").then(({ createReadStream }) => {
      const s = createReadStream(path);
      s.on("data", (d) => h.update(d));
      s.on("end", () => res(h.digest("hex")));
      s.on("error", rej);
    }, rej);
  });
}

async function loadManifest(src) {
  // Accept both a URL and a local path - keeps offline/dev use simple.
  if (/^https?:\/\//.test(src)) {
    const r = await fetch(src);
    if (!r.ok) throw new Error(`manifest fetch failed: ${r.status} ${src}`);
    return r.json();
  }
  // Guard the parse explicitly: a truncated or HTML-error manifest is the most
  // common real-world failure (CDN error page served as JSON), and a raw
  // SyntaxError here would be opaque. Surface the source instead.
  const raw = await readFile(src, "utf8");
  try {
    return JSON.parse(raw);
  } catch (e) {
    throw new Error(
      `manifest at ${src} is not valid JSON (${e.message}); ` +
        `first bytes: ${raw.slice(0, 60).replace(/\s+/g, " ")}`,
    );
  }
}

async function fetchFile(url, destPath) {
  const r = await fetch(url);
  if (!r.ok) throw new Error(`download failed: ${r.status} ${url}`);
  const buf = Buffer.from(await r.arrayBuffer());
  await mkdir(dirname(destPath), { recursive: true });
  // Write to a temp name then rename: a partially-downloaded .db must never
  // appear at the final path, or the app could open a truncated database.
  const tmp = `${destPath}.part`;
  await writeFile(tmp, buf);
  await rename(tmp, destPath);
  return buf.length;
}

async function main() {
  console.log(`[registry-seed] manifest: ${manifestSrc}`);
  console.log(`[registry-seed] dest:     ${dest}`);

  const m = await loadManifest(manifestSrc);
  if (!m?.files?.length) throw new Error("manifest has no files[]");
  console.log(`[registry-seed] pack ${m.name} v${m.version} (${m.files.length} files)\n`);

  let ok = 0,
    fetched = 0,
    bad = 0;

  for (const f of m.files) {
    const target = join(dest, f.path);
    const exists = existsSync(target);

    if (exists && !force) {
      const got = await sha256File(target);
      if (got === f.sha256) {
        console.log(`  ok       ${f.path}`);
        ok++;
        continue;
      }
      // Corrupted or stale - fall through and re-download.
      console.log(`  MISMATCH ${f.path} -> refetching`);
    }

    if (verifyOnly) {
      console.log(`  MISSING  ${f.path}`);
      bad++;
      continue;
    }

    // Resolve the download location relative to the manifest's own path. Two
    // cases matter:
    //   - remote manifest -> resolve against its URL (works for GitHub Releases
    //     and R2, where the payload sits next to manifest.json)
    //   - local manifest  -> resolve against its directory on disk and read
    //     directly. Node's fetch() does not handle file:// URLs reliably, and
    //     the URL()-base trick turns 'C:\\...' into an un-fetchable path on
    //     Windows, so local sources bypass fetch entirely.
    let src;
    try {
      src = f.url ?? (/^https?:\/\//.test(manifestSrc)
        ? new URL(f.path, manifestSrc).href
        : join(dirname(resolve(manifestSrc)), f.path));
    } catch (e) {
      throw new Error(`cannot resolve source for ${f.path}: ${e.message}`);
    }

    try {
      let bytes;
      if (/^https?:\/\//.test(src)) {
        bytes = await fetchFile(src, target);
      } else {
        // Local source. Still write via temp+rename so a partial copy never
        // lands at the final path.
        const buf = await readFile(src);
        await mkdir(dirname(target), { recursive: true });
        await writeFile(`${target}.part`, buf);
        await rename(`${target}.part`, target);
        bytes = buf.length;
      }
      const got = await sha256File(target);
      if (got !== f.sha256) {
        console.log(`  BAD HASH ${f.path} (expected ${f.sha256.slice(0, 12)}…, got ${got.slice(0, 12)}…)`);
        bad++;
      } else {
        console.log(`  fetched  ${f.path} (${(bytes / 1048576).toFixed(1)} MB)`);
        fetched++;
      }
    } catch (e) {
      console.log(`  ERROR    ${f.path}: ${e.message}`);
      bad++;
    }
  }

  console.log(`\n[registry-seed] ok=${ok} fetched=${fetched} failed=${bad}`);
  if (bad > 0) process.exitCode = 1;
}

main().catch((e) => {
  console.error(`[registry-seed] fatal: ${e.message}`);
  process.exitCode = 1;
});
