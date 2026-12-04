// download-embed-model.mjs — fetch the bundled MiniLM ONNX sentence-transformer
// model that powers semantic/vector memory search.
//
// The Go embedder (go/internal/memorystore/local_embed.go) loads
// model.onnx + tokenizer.json via hugot. Without these files,
// EmbedderAvailable() is false and semantic search silently degrades to
// keyword/FTS search (the "empty core" — a dashboard of zeros). The kernel's
// own error text says "run the model downloader"; this is that downloader.
//
// Usage: node scripts/download-embed-model.mjs
// Target dir: HYPERNEXUS_EMBED_MODEL_PATH, else ~/.hypernexus/models/all-MiniLM-L6-v2
import { createWriteStream, existsSync, mkdirSync, statSync } from "node:fs";
import { join } from "node:path";
import { Readable } from "node:stream";
import { pipeline } from "node:stream/promises";
import os from "node:os";

const MODEL_DIR =
  process.env.HYPERNEXUS_EMBED_MODEL_PATH ||
  join(os.homedir(), ".hypernexus", "models", "all-MiniLM-L6-v2");

const BASE = "https://huggingface.co/sentence-transformers/all-MiniLM-L6-v2/resolve/main";
// dest, remote path, expected byte size (verified 2026-11-27)
const FILES = [
  { dest: "model.onnx", path: "onnx/model.onnx", size: 90405214 },
  { dest: "tokenizer.json", path: "tokenizer.json", size: 466247 },
];

mkdirSync(MODEL_DIR, { recursive: true });

async function download(dest, url, expectedSize) {
  const res = await fetch(url, { redirect: "follow" });
  if (!res.ok || !res.body) throw new Error(`HTTP ${res.status} for ${url}`);
  const total = Number(res.headers.get("content-length")) || 0;
  if (total && expectedSize && total !== expectedSize) {
    throw new Error(`content-length mismatch for ${dest}: server=${total} expected=${expectedSize}`);
  }
  let received = 0;
  const mb = (n) => (n / (1024 * 1024)).toFixed(1);
  const tracker = new TransformStream({
    transform(chunk, controller) {
      received += chunk.length;
      process.stderr.write(`\r  ${dest} ${mb(received)} / ${mb(total || expectedSize)} MB`);
      controller.enqueue(chunk);
    },
  });
  await pipeline(Readable.fromWeb(res.body), tracker, createWriteStream(dest));
  process.stderr.write("\n");
  if (expectedSize && received !== expectedSize) {
    throw new Error(`size mismatch for ${dest}: got ${received}, want ${expectedSize}`);
  }
  return received;
}

let changed = false;
for (const f of FILES) {
  const dest = join(MODEL_DIR, f.dest);
  if (existsSync(dest)) {
    const cur = statSync(dest).size;
    if (cur === f.size) {
      console.log(`\u2713 ${f.dest} already present (${cur} bytes)`);
      continue;
    }
    console.log(`\u21bb ${f.dest} present but wrong size (${cur} vs ${f.size}) — re-downloading`);
  }
  changed = true;
  console.log(`\u2193 ${f.dest}`);
  await download(dest, `${BASE}/${f.path}`, f.size);
  console.log(`\u2713 ${f.dest} (${statSync(dest).size} bytes)`);
}

console.log(`\nEmbedding model ready at ${MODEL_DIR}`);
if (changed) console.log("Restart the kernel (bin/swap-kernel.ps1) so the embedder loads it.");
