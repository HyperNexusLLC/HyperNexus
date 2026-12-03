#!/usr/bin/env node
/**
 * A2A Cross-Implementation Conformance Proof
 *
 * Proves the HyperNexus kernel's K1-K6 surface speaks the SAME canonical
 * protocol as the reference implementation (AngelAgent/docs/A2A_INTEROP.md §2,
 * reference vectors: AngelAgent/backend/src/messaging.js) — not a lookalike.
 *
 * Method: sign real envelopes with the REFERENCE implementation's own code
 * and require the kernel to accept them. Ed25519 verifies the exact bytes, so
 * a 200 from the kernel PROVES the canonical strings are byte-identical on
 * both sides. Then run the negative cases (tamper, replay) that the interop
 * ship-gate demands.
 *
 * Usage: node scripts/a2a-conformance.cjs   (kernel on :7778)
 * Exit 0 = conformance proven; non-zero = protocol drift.
 */

const path = require("node:path");

const KERNEL = process.env.KERNEL_URL || "http://127.0.0.1:7778";
const REFERENCE = path.resolve(
	__dirname,
	"../../AngelAgent/backend/src/messaging.js",
);

let passed = 0;
let failed = 0;

function check(name, ok, detail) {
	if (ok) {
		passed++;
		console.log(`  ✅ ${name}`);
	} else {
		failed++;
		console.log(`  🟥 ${name}${detail ? ` — ${detail}` : ""}`);
	}
}

async function post(p, body) {
	const res = await fetch(KERNEL + p, {
		method: "POST",
		headers: { "content-type": "application/json" },
		body: JSON.stringify(body),
	});
	let json = null;
	try {
		json = await res.json();
	} catch {
		/* non-JSON response */
	}
	return { status: res.status, json };
}

async function main() {
	// The reference implementation — imported live from the interop's
	// designated source of truth.
	const ref = await import("file://" + REFERENCE.replace(/\\/g, "/"));
	const { generateIdentity, signEnvelope, canonicalEnvelope } = ref;

	console.log("A2A conformance: reference implementation signs → HyperNexus kernel verifies\n");

	const alice = generateIdentity();
	const bob = generateIdentity();

	// Register both identities on the kernel (public keys only — private keys
	// never leave this process, mirroring the extension's key custody).
	for (const [id, ident] of [["ref-alice", alice], ["ref-bob", bob]]) {
		const { status } = await post("/api/a2a/register", {
			id,
			platform: "conformance-proof",
			machine: "laptop",
			role: "agent",
			publicKeyPem: ident.publicKeyPem,
			tenant: "conformance",
		});
		check(`register ${id}`, status === 200, `HTTP ${status}`);
	}

	// ── Gate: one REAL signed message through the reference implementation ──
	const ts = Date.now();
	const envelope = {
		sender: "ref-alice",
		to: "ref-bob",
		channelId: "",
		ts,
		nonce: "conf-" + ts,
		body: "interop proof: this envelope is signed by AngelAgent's messaging.js",
	};
	envelope.signature = signEnvelope(alice.privateKeyPem, envelope);

	const accepted = await post("/api/a2a/envelope", envelope);
	check(
		"reference-signed envelope accepted (canonical strings byte-identical)",
		accepted.status === 200,
		`HTTP ${accepted.status} ${JSON.stringify(accepted.json)}`,
	);
	check(
		"kernel-assigned store fields present",
		accepted.json?.data?.id && accepted.json?.data?.at > 0,
		JSON.stringify(accepted.json?.data),
	);

	// ── Negative: tampered body must fail the SAME signature check ──
	const tampered = { ...envelope, body: envelope.body + " (tampered)", nonce: "conf-tamper-" + ts };
	const tamperedRes = await post("/api/a2a/envelope", tampered);
	check(
		"tampered body rejected 403 (forge)",
		tamperedRes.status === 403,
		`HTTP ${tamperedRes.status}`,
	);

	// ── Negative: replay of the accepted envelope must be 409 ──
	const replay = await post("/api/a2a/envelope", envelope);
	check("replayed envelope rejected 409", replay.status === 409, `HTTP ${replay.status}`);

	// ── Negative: signature by the WRONG key (bob signs as alice) ──
	const forged = {
		sender: "ref-alice",
		to: "ref-bob",
		channelId: "",
		ts: Date.now(),
		nonce: "conf-forge-" + ts,
		body: "bob speaking as alice",
	};
	forged.signature = signEnvelope(bob.privateKeyPem, forged);
	const forgedRes = await post("/api/a2a/envelope", forged);
	check("wrong-key signature rejected 403", forgedRes.status === 403, `HTTP ${forgedRes.status}`);

	// ── Bidirectional canonical assertion (belt and braces): the bytes the
	// reference signs over must equal the bytes the kernel signs over. Since
	// the kernel accepted the signature, this is proven by construction — but
	// print the canonical so the proof log shows it. ──
	console.log(`\n  canonical (reference): ${JSON.stringify(canonicalEnvelope(envelope))}`);

	console.log(`\n${passed} passed, ${failed} failed`);
	process.exitCode = failed > 0 ? 1 : 0;
}

main().catch((e) => {
	console.error(`conformance proof crashed: ${e?.message || e}`);
	process.exitCode = 1;
});
