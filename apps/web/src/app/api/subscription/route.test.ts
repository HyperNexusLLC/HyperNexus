import { NextRequest } from "next/server";
import { describe, expect, it } from "vitest";
import { AUTH_COOKIE_NAME, signAccessToken } from "@/lib/jwt";
import { GET, PATCH, POST } from "./route";

const url = "http://localhost/api/subscription";

function sessionToken(userId: string): string {
	return signAccessToken({
		userId,
		email: `${userId}@example.test`,
		name: "Subscription test user",
	}).token;
}

describe("subscription access", () => {
	it("requires authentication for every method", async () => {
		expect((await GET(new NextRequest(url))).status).toBe(401);
		expect((await POST(new NextRequest(url, { method: "POST" }))).status).toBe(401);
		expect((await PATCH(new NextRequest(url, { method: "PATCH" }))).status).toBe(401);
	});

	it("allows cookie and bearer sessions to access only their own subscription", async () => {
		const owner = "subscription-test-owner";
		const other = "subscription-test-other";
		const ownerHeaders = {
			cookie: `${AUTH_COOKIE_NAME}=${sessionToken(owner)}`,
			"content-type": "application/json",
		};
		const otherHeaders = {
			authorization: `Bearer ${sessionToken(other)}`,
			"content-type": "application/json",
		};
		const body = JSON.stringify({ userId: owner, planId: "test-plan" });

		const forbiddenCreate = await POST(new NextRequest(url, { method: "POST", headers: otherHeaders, body }));
		expect(forbiddenCreate.status).toBe(403);
		const created = await POST(new NextRequest(url, { method: "POST", headers: ownerHeaders, body }));
		expect(created.status).toBe(200);
		const { subscription } = await created.json();
		const own = await GET(new NextRequest(url, { headers: ownerHeaders }));
		expect(await own.json()).toMatchObject({ subscription: { id: subscription.id, userId: owner } });
		const forbiddenRead = await GET(new NextRequest(`${url}?userId=${owner}`, { headers: otherHeaders }));
		expect(forbiddenRead.status).toBe(403);

		const patch = JSON.stringify({ subscriptionId: subscription.id, action: "cancel" });
		const forbiddenUpdate = await PATCH(new NextRequest(url, { method: "PATCH", headers: otherHeaders, body: patch }));
		expect(forbiddenUpdate.status).toBe(404);
		const updated = await PATCH(new NextRequest(url, { method: "PATCH", headers: ownerHeaders, body: patch }));
		expect(updated.status).toBe(200);
		expect(await updated.json()).toMatchObject({ subscription: { cancelAtPeriodEnd: true } });
	});
});
