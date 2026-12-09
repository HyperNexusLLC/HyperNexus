import { afterEach, describe, expect, it, vi } from "vitest";
import { legacyNexusEnvKey, nexusEnv } from "./nexus-env";

afterEach(() => vi.unstubAllEnvs());

describe("build branding", () => {
	it.each([
		["hypernexus", "HyperNexus", "HN"],
		["tormentnexus", "TormentNexus", "TN"],
	])("selects the %s labels", async (slug, name, mono) => {
		vi.resetModules();
		vi.stubEnv("NEXT_PUBLIC_HN_EDITION", slug);
		const { productBrand } = await import("./product-brand");
		expect(productBrand).toEqual({ name, slug, mono });
	});

	it("prefers Nexus settings while still reading older variables", () => {
		vi.stubEnv("NEXUS_EXAMPLE", "");
		vi.stubEnv(legacyNexusEnvKey("EXAMPLE"), "original");
		expect(nexusEnv("EXAMPLE")).toBe("original");
		vi.stubEnv("NEXUS_EXAMPLE", "current");
		expect(nexusEnv("EXAMPLE")).toBe("current");
	});
});
