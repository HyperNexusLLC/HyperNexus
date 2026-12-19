"use client";

import { PageHeader } from "@/components/PageHeader";
import { PageStatusBanner } from "@/components/PageStatusBanner";
import ApiKeysDashboard from "../mcp/api-keys/view";

// Standalone Vault screen. Until now /dashboard/vault did not exist at
// all (404 on the running dashboard); the secret-vault surface itself
// has existed all along as the Enclave console mounted inside the MCP
// page's api-keys tab (tenants, API keys, secrets, and capability
// grants over /api/enclave/*). This page renders that same console as
// its own screen so the vault is a real destination instead of a tab
// inside another surface.
export default function VaultPage() {
	return (
		<div className="flex flex-col min-h-full bg-slate-950 text-slate-100">
			<div className="p-6 pb-0 space-y-6">
				<PageHeader
					title="Vault"
					description="The Enclave secret vault: tenants, API keys, secrets, and capability grants, managed live against the kernel's /api/enclave/* surface."
				/>
				<PageStatusBanner
					status="experimental"
					message="This is the same Enclave console as the MCP page's API Keys tab, mounted standalone; changes here are changes to the live vault."
				/>
			</div>
			<ApiKeysDashboard />
		</div>
	);
}
