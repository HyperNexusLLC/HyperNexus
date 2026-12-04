import { NextRequest } from "next/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { DELETE, GET, PATCH, POST, PUT } from "./route";

describe("/api/go/[...path] reverse proxy route", () => {
	const originalFetch = global.fetch;
	const originalGoBase = process.env.HYPERNEXUS_GO_API_BASE;

	beforeEach(() => {
		process.env.HYPERNEXUS_GO_API_BASE = "http://127.0.0.1:7778/";
	});

	afterEach(() => {
		global.fetch = originalFetch;
		if (originalGoBase === undefined) {
			delete process.env.HYPERNEXUS_GO_API_BASE;
		} else {
			process.env.HYPERNEXUS_GO_API_BASE = originalGoBase;
		}
	});

	it("forwards GET requests with authorization and cookie headers while preserving subpaths", async () => {
		global.fetch = vi.fn(async (input, init) => {
			expect(String(input)).toBe(
				"http://127.0.0.1:7778/api/observability/summary?limit=5",
			);
			expect(init?.method).toBe("GET");
			expect(init?.headers).toMatchObject({
				accept: "application/json",
				authorization: "Bearer test-session-token",
				cookie: "hn_session=abc123",
			});
			return new Response(
				JSON.stringify({ status: "healthy", version: "1.0.78" }),
				{ status: 200, headers: { "content-type": "application/json" } },
			);
		}) as typeof fetch;

		const req = new NextRequest(
			"http://localhost:7779/api/go/api/observability/summary?limit=5",
			{
				headers: {
					authorization: "Bearer test-session-token",
					cookie: "hn_session=abc123",
				},
			},
		);
		const res = await GET(req, {
			params: Promise.resolve({ path: ["api", "observability", "summary"] }),
		});
		expect(res.status).toBe(200);
		expect(await res.json()).toEqual({ status: "healthy", version: "1.0.78" });
	});

	it("remaps legacy dashboard root aliases while prefixing bare endpoints with api/", async () => {
		const seen: string[] = [];
		global.fetch = vi.fn(async (input) => {
			seen.push(String(input));
			return new Response(JSON.stringify({ ok: true }), {
				status: 200,
				headers: { "content-type": "application/json" },
			});
		}) as typeof fetch;

		await GET(new NextRequest("http://localhost:7779/api/go/api/observability"), {
			params: Promise.resolve({ path: ["api", "observability"] }),
		});
		await GET(new NextRequest("http://localhost:7779/api/go/mcp/status"), {
			params: Promise.resolve({ path: ["mcp", "status"] }),
		});
		await GET(new NextRequest("http://localhost:7779/api/go/health"), {
			params: Promise.resolve({ path: ["health"] }),
		});

		expect(seen).toEqual([
			"http://127.0.0.1:7778/api/pulse/status",
			"http://127.0.0.1:7778/api/mcp/status",
			"http://127.0.0.1:7778/health",
		]);
	});

	it("supports POST, PUT, PATCH, and DELETE with optional JSON payloads and auth headers", async () => {
		const calls: Array<{
			url: string;
			method?: string;
			body?: unknown;
			headers?: unknown;
		}> = [];
		global.fetch = vi.fn(async (input, init) => {
			calls.push({
				url: String(input),
				method: init?.method,
				body: init?.body,
				headers: init?.headers,
			});
			return new Response(JSON.stringify({ success: true }), {
				status: 200,
				headers: { "content-type": "application/json" },
			});
		}) as typeof fetch;

		await POST(
			new NextRequest("http://localhost:7779/api/go/api/memory/facts/add", {
				method: "POST",
				headers: {
					"content-type": "application/json",
					authorization: "Bearer tok-post",
				},
				body: JSON.stringify({ content: "hello" }),
			}),
			{ params: Promise.resolve({ path: ["api", "memory", "facts", "add"] }) },
		);

		await PUT(
			new NextRequest("http://localhost:7779/api/go/api/memory/update", {
				method: "PUT",
				headers: { "x-api-key": "hn-key-1" },
				body: JSON.stringify({ id: "m1", content: "updated" }),
			}),
			{ params: Promise.resolve({ path: ["api", "memory", "update"] }) },
		);

		await PATCH(
			new NextRequest("http://localhost:7779/api/go/api/memory/update", {
				method: "PATCH",
				body: JSON.stringify({ id: "m1", tags: ["patched"] }),
			}),
			{ params: Promise.resolve({ path: ["api", "memory", "update"] }) },
		);

		const delRes = await DELETE(
			new NextRequest(
				"http://localhost:7779/api/go/api/memory/scratchpad?key=temp_key",
				{
					method: "DELETE",
					headers: { authorization: "Bearer tok-del" },
				},
			),
			{ params: Promise.resolve({ path: ["api", "memory", "scratchpad"] }) },
		);

		expect(delRes.status).toBe(200);
		expect(calls).toHaveLength(4);
		expect(calls[0]).toMatchObject({
			url: "http://127.0.0.1:7778/api/memory/facts/add",
			method: "POST",
			body: JSON.stringify({ content: "hello" }),
			headers: {
				authorization: "Bearer tok-post",
				"content-type": "application/json",
			},
		});
		expect(calls[1]).toMatchObject({
			url: "http://127.0.0.1:7778/api/memory/update",
			method: "PUT",
			body: JSON.stringify({ id: "m1", content: "updated" }),
			headers: {
				"x-api-key": "hn-key-1",
			},
		});
		expect(calls[2]).toMatchObject({
			url: "http://127.0.0.1:7778/api/memory/update",
			method: "PATCH",
		});
		expect(calls[3]).toMatchObject({
			url: "http://127.0.0.1:7778/api/memory/scratchpad?key=temp_key",
			method: "DELETE",
			body: undefined,
			headers: {
				authorization: "Bearer tok-del",
			},
		});
	});

	it("returns 502 JSON envelope when the Go kernel is unreachable", async () => {
		global.fetch = vi.fn(async () => {
			throw new Error("connect ECONNREFUSED 127.0.0.1:7778");
		}) as typeof fetch;

		const res = await DELETE(
			new NextRequest("http://localhost:7779/api/go/api/memory/delete?id=x", {
				method: "DELETE",
			}),
			{ params: Promise.resolve({ path: ["api", "memory", "delete"] }) },
		);

		expect(res.status).toBe(502);
		expect(await res.json()).toEqual({
			success: false,
			error: "connect ECONNREFUSED 127.0.0.1:7778",
			kernelURL: "http://127.0.0.1:7778/api/memory/delete?id=x",
		});
	});
});
