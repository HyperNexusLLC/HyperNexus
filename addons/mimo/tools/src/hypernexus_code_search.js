import { z } from "zod";

const API = (typeof process !== "undefined" && (process.env.HYPERNEXUS_URL || process.env.HN_URL)) || "http://127.0.0.1:7778";
async function hnFetch(path, opts) {
  const url = API.replace(/\/$/, "") + path;
  let res;
  try {
    res = await fetch(url, {
      headers: { "Content-Type": "application/json", ...(opts && opts.headers) },
      ...opts,
    });
  } catch (e) {
    return { error: "HyperNexus kernel unreachable at " + API + ": " + (e && e.message ? e.message : String(e)) + ". Start it with: hypernexus serve" };
  }
  const text = await res.text();
  try { return JSON.parse(text); } catch { return { status: res.status, body: text }; }
}
function fmt(obj) {
  if (obj == null) return "(no data)";
  if (typeof obj === "string") return obj;
  try { return JSON.stringify(obj, null, 2); } catch { return String(obj); }
}


export default {
  description: "Search codebase symbols, definitions, or references through the HyperNexus RepoGraph.\nArguments:\n- query: symbol name or search pattern.\n- mode: 'symbols' (default), 'definitions', 'references', or 'pattern'.\n- path: optional path substring filter.",
  args: { query: z.string().min(1), mode: z.enum(["symbols", "definitions", "references", "pattern", "ast", "semantic"]).optional(), path: z.string().optional() },
  async execute(args) {
    const mode = (args.mode || "symbols").toLowerCase();
    if (mode === "pattern") {
      const data = await hnFetch("/api/agent/tool", {
        method: "POST",
        body: JSON.stringify({ name: "grep", arguments: { pattern: args.query, path: args.path || "" } }),
      });
      if (data.error) return data.error;
      return fmt(data);
    }
    const route = mode === "definitions"
      ? "/api/repograph/definitions?symbol=" + encodeURIComponent(args.query)
      : mode === "references"
        ? "/api/repograph/references?symbol=" + encodeURIComponent(args.query)
        : "/api/repograph/search?q=" + encodeURIComponent(args.query) + "&limit=20";
    const data = await hnFetch(route);
    if (data.error) return data.error;
    return fmt(data);
  },
};
