const isDev = process.env.NODE_ENV === "development";
const isWin = typeof process !== 'undefined' && process.platform === 'win32';
const isExport = process.env.NEXT_EXPORT === "true";
const edition = process.env.HN_EDITION?.trim().toLowerCase() || "hypernexus";
const legacyBrand = ["torment", "nexus"].join("");

if (!["hypernexus", "corporate", legacyBrand].includes(edition)) {
	throw new Error("HN_EDITION must select hypernexus or tormentnexus");
}

/** @type {import('next').NextConfig} */
const nextConfig = {
	env: {
		NEXT_PUBLIC_HN_EDITION: edition === legacyBrand
			? "tormentnexus"
			: "hypernexus",
	},
	...(!isExport && {
	async redirects() {
		return [
			{
				source: `/dashboard/mcp/${legacyBrand}`,
				destination: "/dashboard/mcp/nexus",
				permanent: false,
			},
		];
	},
	}),
	// Skip static generation for pages that need runtime data
	output: isExport ? "export" : "standalone",
	// HN_DIST_DIR escape hatch: lets a build target another dist dir when the
	// default one is blocked by a stale locked handle (2026-12-04: an elevated
	// wedged dashboard held .next-build/standalone/apps/web as CWD and blocked
	// deletion; building to a fresh dir and merging in works).
	distDir: process.env.HN_DIST_DIR || (isExport ? "out" : (isDev ? ".next-dev" : ".next-build")),

	// Skip static page generation
	skipTrailingSlashRedirect: true,
	// Allow cross-origin dev requests from Go sidecar proxy
	allowedDevOrigins: ["127.0.0.1"],

	// Disable static optimization for all pages
	images: {
		unoptimized: true,
	},

	// Disable strict mode to avoid double renders
	reactStrictMode: false,

	// Transpile packages
	transpilePackages: ["@hypernexus/ui"],
	transpilePackages: ["@tormentnexus/ui"],

	// Turbopack config (Next.js 16 default)
	turbopack: {
		root: require("path").resolve(__dirname, "..", ".."),
	},

	// Silence type errors during build
	typescript: {
		ignoreBuildErrors: false,
	},
};

module.exports = nextConfig;
