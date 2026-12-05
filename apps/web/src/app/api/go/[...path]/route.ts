import { nexusEnv } from "@/lib/nexus-env";
import { type NextRequest, NextResponse } from "next/server";

function ensureLoopbackNoProxy(): void {
	for (const envKey of ["NO_PROXY", "no_proxy"]) {
		const existing = (process.env[envKey] || "")
			.split(",")
			.map((entry) => entry.trim())
			.filter(Boolean);
		const merged = new Set(existing);
		for (const host of ["127.0.0.1", "localhost", "::1"]) {
			merged.add(host);
		}
		process.env[envKey] = Array.from(merged).join(",");
	}
}

ensureLoopbackNoProxy();

function resolveKernelBase(): string {
	const raw =
		process.env.HYPERNEXUS_GO_API_BASE ||
		process.env.HYPERNEXUS_TN_KERNEL_URL ||
		nexusEnv("TN_KERNEL_URL") ||
		nexusEnv("GO_API_BASE") ||
		"http://127.0.0.1:7778";
	return raw.replace(/\/+$/, "");
}

/**
 * TN Kernel reverse proxy.
 *
 * Browser requests to /api/go/<path> are forwarded to the TN Kernel
 * at <kernelBase>/<path>. The path is passed through verbatim so
 * that callers can target any kernel endpoint — e.g. /api/go/health
const GO_SIDECAR_BASE =
	process.env.TORMENTNEXUS_GO_SIDECAR_URL || "http://127.0.0.1:7778";

/**
 * Go sidecar reverse proxy.
 *
 * Browser requests to /api/go/<path> are forwarded to the Go sidecar
 * at GO_SIDECAR_BASE/<path>.  The path is passed through verbatim so
 * that callers can target any sidecar endpoint — e.g. /api/go/health
 * → http://127.0.0.1:7778/health, or /api/go/api/mcp/status →
 * http://127.0.0.1:7778/api/mcp/status.
 */

function remapPath(path: string): string {
	const map: Record<string, string> = {
		"api/imports": "api/import/summary",
		"api/healer": "api/healer/history",
		"api/deerflow": "api/deerflow/status",
		"api/cold-archive": "api/memory/cold-archive",
		"api/cli-harnesses": "api/tools/detect-cli-harnesses",
		"api/cloud-dev": "api/clouddev/sessions",
		"api/browser": "api/browser/status",
		"api/browser-extension": "api/browser-extension/stats",
		"api/logs-metrics": "api/metrics/stats",
		"api/observability": "api/pulse/status",
		"api/mesh": "api/mesh/status",
		"api/runtime": "api/runtime/status",
	};
	if (map[path]) {
		return map[path];
	}
	if (
		!path.startsWith("api/") &&
		!path.startsWith("trpc/") &&
		!path.startsWith("health") &&
		!path.startsWith("version") &&
		!path.startsWith("well-known")
	) {
		return "api/" + path;
	}
	return path;
}

const FORWARDED_AUTH_HEADERS = [
	"authorization",
	"cookie",
	"x-api-key",
	"x-hypernexus-token",
] as const;
export async function GET(
	request: NextRequest,
	{ params }: { params: Promise<{ path: string[] }> },
) {
	const resolvedParams = await params;
	const pathSegments = resolvedParams.path.join("/");
	const targetURL = `${GO_SIDECAR_BASE}/${remapPath(pathSegments)}`;

function buildUpstreamHeaders(
	request: Request,
	hasBody: boolean,
): Record<string, string> {
	const headers: Record<string, string> = {
		accept: request.headers.get("accept") || "application/json",
	};
	for (const headerName of FORWARDED_AUTH_HEADERS) {
		const value = request.headers.get(headerName);
		if (value) {
			headers[headerName] = value;
		}
		// Non-JSON response — pass through as text
		const text = await response.text();
		return new NextResponse(text, {
			status: response.status,
			headers: { "content-type": contentType },
		});
	} catch (error) {
		const message =
			error instanceof Error ? error.message : "Go sidecar unreachable";
		return NextResponse.json(
			{ success: false, error: message, sidecarURL: targetURL },
			{ status: 502 },
		);
	}
	if (hasBody) {
		headers["content-type"] =
			request.headers.get("content-type") || "application/json";
	}
	return headers;
}

function resolveSearch(request: NextRequest | Request): string {
	if ("nextUrl" in request && request.nextUrl) {
		return request.nextUrl.search || "";
	}
	return new URL(request.url).search || "";
}

async function proxyKernelRequest(
	method: "GET" | "POST" | "PUT" | "PATCH" | "DELETE",
	request: NextRequest | Request,
	context: { params: Promise<{ path: string[] }> },
) {
	const resolvedParams = await context.params;
	const pathSegments = resolvedParams.path.join("/");
	const search = resolveSearch(request);
	const targetURL = `${resolveKernelBase()}/${remapPath(pathSegments)}${search}`;
	const targetURL = `${GO_SIDECAR_BASE}/${remapPath(pathSegments)}`;

	try {
		let body: string | undefined;
		if (method !== "GET") {
			const raw = await request.text();
			if (raw.length > 0) {
				body = raw;
			}
		}

		const timeoutMs = method === "GET" ? 5000 : 10000;
		const response = await fetch(targetURL, {
			method,
			headers: buildUpstreamHeaders(request, body !== undefined),
			body,
			signal: AbortSignal.timeout(timeoutMs),
		});

		const respContentType = response.headers.get("content-type") || "";
		if (respContentType.includes("application/json")) {
			const data = await response.json();
			return NextResponse.json(data, { status: response.status });
		}
		const text = await response.text();
		return new NextResponse(text, {
			status: response.status,
			headers: respContentType ? { "content-type": respContentType } : undefined,
		});
	} catch (error) {
		const message =
			error instanceof Error ? error.message : "TN Kernel unreachable";
		return NextResponse.json(
			{ success: false, error: message, kernelURL: targetURL },
			error instanceof Error ? error.message : "Go sidecar unreachable";
		return NextResponse.json(
			{ success: false, error: message, sidecarURL: targetURL },
			{ status: 502 },
		);
	}
}

export async function GET(
	request: NextRequest,
	context: { params: Promise<{ path: string[] }> },
) {
	return proxyKernelRequest("GET", request, context);
}

export async function POST(
	request: NextRequest,
	context: { params: Promise<{ path: string[] }> },
) {
	return proxyKernelRequest("POST", request, context);
}

export async function PUT(
	request: NextRequest,
	context: { params: Promise<{ path: string[] }> },
) {
	return proxyKernelRequest("PUT", request, context);
}

export async function PATCH(
	request: NextRequest,
	context: { params: Promise<{ path: string[] }> },
) {
	return proxyKernelRequest("PATCH", request, context);
}

export async function DELETE(
	request: NextRequest,
	context: { params: Promise<{ path: string[] }> },
) {
	return proxyKernelRequest("DELETE", request, context);
}
