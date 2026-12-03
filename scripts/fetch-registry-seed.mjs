#!/usr/bin/env node
/**
 * fetch-registry-seed.mjs — manifest-driven registry seed loader.
 *
 * WHY THIS EXISTS
 * ---------------
 * The registry .db files used to be tracked with git-LFS. That was a mistake:
 * SQLite state is mutable runtime data, not source. Re-snapshotting it on every
 * commit produced 218 LFS blobs / ~15GB and eventually blew the GitLab storage
 * quota, so pushes started failing outright. The .db-wal and .db-shm entries
 * were outright bugs — SQLite transaction journals, which change on every
 * write, versioned as binary blobs.
 *
 * This replaces all of that with a downloadable addon pack — the same pattern
 * game engines use for DLC/asset packs. It is not a workaround; it is the
 * correct design for shipping mutable binary state.
 *
 * HOW IT WORKS
 *   1. read manifest.json   (pack URL + per-file sha256/size)
 *   2. download the single tarball (skipped if already cached + verified)
 *   3. verify the tarball's own sha256
 *   4. extract it
 *   5. verify every extracted file's sha256
 *
 * The two-level verification matters: the pack hash catches a corrupted or
 * tampered download; the per-file hashes catch a bad extraction and give you
 * per-file integrity after the fact.
 *
 * USAGE
 *   node scripts/fetch-registry-seed.mjs                 # fetch + extract
 *   node scripts/fetch-registry-seed.mjs --manifest <url-or-path>
 *   node scripts/fetch-registry-seed.mjs --dest ./data
 *   node scripts/fetch-registry-seed.mjs --verify-only   # check, don't download
 *   node scripts/fetch-registry-seed.mjs --force         # re-download
 *
 * ALTERNATIVES CONSIDERED
 *   - Keep LFS, raise the quota: fails again as state keeps growing. Rejected.
 *   - Rewrite history to strip LFS: that is exactly the "history reset" that
 *     caused the two-root disaster. Rejected hard — never rewrite history to
 *     reclaim space when a backup will do.
 *   - Ship in git normally: 30MB blobs per commit. Rejected.
 *   - Cloudflare R2 + signed URLs: correct once packs outgrow GitHub's limits.
 *     The manifest format already supports it — just change the pack URL.
 */

import { createHash } from "node:crypto";
import { mkdir, readFile, writeFile, rename, rm } from "node:fs/promises";
import { existsSync } from "node:fs";
import { dirname, join, resolve, basename } from "node:path";
import { homedir } from "node:os";
import { execFile } from "node:child_process";
import { promisify } from "node:util";

const run = promisify(execFile);

// Points at the published GitHub Release (tag v1.0.5-registry-seed). A local
// path also works for offline/dev use — see resolveSource().
const DEFAULT_MANIFEST =
  "https://github.com/HyperNexusLLC/HyperNexus/releases/download/v1.0.5-registry-seed/registry-seed-1.0.5.manifest.json";

// Runtime state, so it lands OUTSIDE the repo. Another lesson from the LFS
// mess: state left in the working tree gets committed by accident.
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
  // Accept both a URL and a local path — keeps offline/dev use simple.
  let raw;
  if (/^https?:\/\//.test(src)) {
    const r = await fetch(src);
    if (!r.ok) throw new Error(`manifest fetch failed: ${r.status} ${src}`);
    raw = await r.text();
  } else {
    raw = await readFile(src, "utf8");
  }
  // Guard the parse explicitly: a truncated or HTML-error manifest is the most
  // common real-world failure (CDN error page served as JSON), and a raw
  // SyntaxError here would be opaque. Surface the source instead.
  try {
    return JSON.parse(raw);
  } catch (e) {
    throw new Error(
      `manifest at ${src} is not valid JSON (${e.message}); ` +
        `first bytes: ${raw.slice(0, 60).replace(/\s+/g, " ")}`,
    );
  }
}

// Resolve a source that may be an https URL or a local path, relative to the
// manifest's own location. Node's fetch() does not handle file:// reliably and
// the URL()-base trick turns 'C:\…' into an un-fetchable path on Windows, so
// local sources bypass fetch entirely.
function resolveSource(rel, base) {
  if (/^https?:\/\//.test(rel)) return { url: rel };
  const baseIsUrl = /^https?:\/\//.test(base);
  return baseIsUrl
    ? { url: new URL(rel, base).href }
    : { path: join(dirname(resolve(base)), rel) };
}

async function readSource(src) {
  if (src.url) {
    const r = await fetch(src.url);
    if (!r.ok) throw new Error(`download failed: ${r.status} ${src.url}`);
    return Buffer.from(await r.arrayBuffer());
  }
  return readFile(src.path);
}

// Always write via temp+rename. A partially-written .db must never appear at
// the final path, or the app could open a truncated database.
async function writeAtomic(path, buf) {
  await mkdir(dirname(path), { recursive: true });
  const tmp = `${path}.part`;
  await writeFile(tmp, buf);
  await rename(tmp, path);
}

async function extractTarGz(archivePath, destDir) {
  await mkdir(destDir, { recursive: true });
  // Two Windows portability notes:
  //  1. GNU tar parses 'C:\…' as [user@]host:path and tries to connect to a
  //     host named "C". --force-local tells it the colon is a drive letter.
  //     BSD tar (macOS) accepts the flag too, so this stays portable.
  //  2. Do NOT pass -C <destDir>. execFile hands the path over verbatim and
  //     Windows path separators get mangled in transit. Instead run tar with
  //     cwd: destDir and extract in place — no destination argument at all.
  await run("tar", ["--force-local", "-xzf", archivePath], {
    cwd: destDir,
    maxBuffer: 1024 * 1024 * 64,
  });
}

async function main() {
  console.log(`[registry-seed] manifest: ${manifestSrc}`);
  console.log(`[registry-seed] dest:     ${dest}`);

  const m = await loadManifest(manifestSrc);
  if (!m?.files?.length) throw new Error("manifest has no files[]");
  if (!m.pack) {
    throw new Error(
      "manifest has no 'pack' block — this loader expects a single downloadable " +
        "archive. Use an older build of this script for per-file manifests.",
    );
  }
  console.log(`[registry-seed] pack ${m.name} v${m.version} (${m.files.length} files)\n`);

  await mkdir(dest, { recursive: true });

  // ---- Phase 1: get the archive -------------------------------------------------
  const packSrc = resolveSource(m.pack.url ?? m.pack.name, manifestSrc);
  const packPath = join(dest, "_packs", m.pack.name);

  // A cached, hash-verified pack is only useful if its contents actually made
  // it onto disk. If any expected file is absent we still need to extract, so
  // check the file list rather than assuming a cache hit means "done".
  let needExtract = force;
  if (!force && existsSync(packPath)) {
    const got = await sha256File(packPath);
    if (got === m.pack.sha256) {
      console.log(`  pack cached   ${m.pack.name} (${(m.pack.size / 1048576).toFixed(1)} MB)`);
      const anyMissing = m.files.some((f) => !existsSync(join(dest, f.path)));
      if (anyMissing) {
        console.log(`  pack contents missing on disk -> extracting`);
        needExtract = true;
      }
    } else {
      console.log(`  pack MISMATCH ${m.pack.name} -> refetching`);
      needExtract = true;
    }
  } else {
    needExtract = true;
  }

  if (needExtract) {
    if (verifyOnly) {
      console.log(`  pack MISSING  ${m.pack.name}`);
      console.log(`\n[registry-seed] pack not present (verify-only, not downloading)`);
      process.exitCode = 1;
      return;
    }
    const buf = await readSource(packSrc);
    await writeAtomic(packPath, buf);
    const got = await sha256File(packPath);
    if (got !== m.pack.sha256) {
      // Never extract an archive we cannot vouch for.
      await rm(packPath, { force: true });
      throw new Error(
        `pack sha256 mismatch after download: expected ${m.pack.sha256}, got ${got}`,
      );
    }
    console.log(`  pack fetched  ${m.pack.name} (${(buf.length / 1048576).toFixed(1)} MB)`);
    await extractTarGz(packPath, dest);
    console.log(`  pack extracted into ${dest}`);
  }

  // ---- Phase 2: verify every file -----------------------------------------------
  let ok = 0,
    bad = 0;

  for (const f of m.files) {
    const target = join(dest, f.path);

    if (!existsSync(target)) {
      console.log(`  MISSING ${f.path}`);
      bad++;
      continue;
    }

    const got = await sha256File(target);
    if (got !== f.sha256) {
      console.log(`  BAD HASH ${f.path} (expected ${f.sha256.slice(0, 12)}…, got ${got.slice(0, 12)}…)`);
      bad++;
    } else {
      console.log(`  ok       ${f.path}`);
      ok++;
    }
  }

  console.log(`\n[registry-seed] ok=${ok} failed=${bad}`);
  if (bad > 0) process.exitCode = 1;
}

main().catch((e) => {
  console.error(`[registry-seed] fatal: ${e.message}`);
  process.exitCode = 1;
});

// Referenced so linters don't flag the import as unused when only the tar path
// is exercised; basename is handy for debugging alternate pack layouts.
void basename;
