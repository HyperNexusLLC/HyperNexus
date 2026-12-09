import HealthDashboard from "./health/view";
import MetricsPage from "./metrics/view";
import SkillsPage from "./skills/view";
import WorkflowsPage from "./workflows/view";
import HealerDashboard from "./healer/view";
import AuditDashboard from "./audit/view";
import SecurityPage from "./security/view";
import CognitiveBrainDashboard from "./brain/view";
import PulsePage from "./pulse/view";

export function DashboardConsolidatedSections() {
	return (
		<>
			{/* ── Consolidated high-value views ── */}
			<section
				id="health-metrics"
				className="scroll-mt-6 space-y-4"
				data-testid="section-health-metrics"
				aria-label="Health and metrics"
			>
				<h2
					className="text-lg font-bold text-white tracking-wide"
					title="Live kernel, MCP, and pipeline health. Red = backend down, never mocked."
				>
					📊 Health &amp; Metrics
				</h2>
				<p
					className="text-xs text-slate-400"
					title="HealthDashboard/MetricsPage/PulsePage stream from the Go kernel via /api/go/. Unreachable backends render an error state."
				>
					System health monitoring, performance metrics, and pulse
					observability. Live from the Go kernel — shows loading, error, and
					empty states, never reassuring fiction.
				</p>
				<div
					className="rounded-xl border border-slate-800 bg-slate-900/40 p-4"
					title="Kernel + service liveness, latency, and uptime"
					data-testid="health-dashboard-wrap"
				>
					<HealthDashboard />
				</div>
				<div
					className="rounded-xl border border-slate-800 bg-slate-900/40 p-4"
					title="Time-series performance metrics (p50/p95, throughput, errors)"
					data-testid="metrics-page-wrap"
				>
					<MetricsPage />
				</div>
				<div
					className="rounded-xl border border-slate-800 bg-slate-900/40 p-4"
					title="Pulse observability: recent activity heartbeat and stall detection"
					data-testid="pulse-page-wrap"
				>
					<PulsePage />
				</div>
			</section>

			<section
				id="skills-workflows"
				className="scroll-mt-6 space-y-4"
				data-testid="section-skills-workflows"
				aria-label="Skills and workflows"
			>
				<h2
					className="text-lg font-bold text-white tracking-wide"
					title="Registered agent skills and runnable workflows. Empty registry renders an empty state, not a spinner."
				>
					⚡ Skills &amp; Workflows
				</h2>
				<p
					className="text-xs text-slate-400"
					title="SkillsPage lists the skill registry; WorkflowsPage runs RECALL→DISCOVER→EXECUTE→PERSIST→VERIFY chains."
				>
					Agent skills registry, workflow engine, and autonomous orchestration.
					Each card handles loading, error (kernel down), and empty (no skills
					yet) states.
				</p>
				<div
					className="rounded-xl border border-slate-800 bg-slate-900/40 p-4"
					title="Skill registry: name, description, version, and enablement"
					data-testid="skills-page-wrap"
				>
					<SkillsPage />
				</div>
				<div
					className="rounded-xl border border-slate-800 bg-slate-900/40 p-4"
					title="Workflow engine: multi-step orchestration runs with persist + verify"
					data-testid="workflows-page-wrap"
				>
					<WorkflowsPage />
				</div>
			</section>

			<section
				id="security-audit"
				className="scroll-mt-6 space-y-4"
				data-testid="section-security-audit"
				aria-label="Security and audit"
			>
				<h2
					className="text-lg font-bold text-white tracking-wide"
					title="RBAC policy, audit trail, and compliance. Denied actions log here."
				>
					🔒 Security &amp; Audit
				</h2>
				<p
					className="text-xs text-slate-400"
					title="SecurityPage shows policy + RBAC; AuditDashboard streams the append-only audit log."
				>
					Security policies, audit logging, and compliance tracking. Policy
					denials and key rotations appear here first.
				</p>
				<div
					className="rounded-xl border border-slate-800 bg-slate-900/40 p-4"
					title="Security posture: policies, RBAC gates, and key hygiene"
					data-testid="security-page-wrap"
				>
					<SecurityPage />
				</div>
				<div
					className="rounded-xl border border-slate-800 bg-slate-900/40 p-4"
					title="Audit trail: who did what, when — filterable, exportable"
					data-testid="audit-dashboard-wrap"
				>
					<AuditDashboard />
				</div>
			</section>

			<section
				id="operator-apis"
				className="scroll-mt-6 space-y-4"
				data-testid="section-operator-apis"
				aria-label="Operator APIs"
			>
				<h2
					className="text-lg font-bold text-white tracking-wide"
					title="Kernel API families without a dedicated page: tool chains, cloud dev, AutoDev, Code Mode, browser controls, director config, Open WebUI, secrets, per-server health."
				>
					🧰 Operator APIs
				</h2>
				<p
					className="text-xs text-slate-400"
					title="Read-only live probes via /api/go/. Mutations for these families stay API-driven so a stray click cannot launch loops or rotate secrets."
				>
					Backend coverage for the long tail of kernel APIs.{" "}
					<a
						className="text-cyan-400 underline"
						href="/dashboard/operator-apis"
						title="Open the Operator APIs page: live read-only status for every previously uncovered API family"
					>
						Open Operator APIs →
					</a>
				</p>
			</section>

			<section
				id="session-replay"
				className="scroll-mt-6 space-y-4"
				data-testid="section-session-replay"
				aria-label="Session replay"
			>
				<h2
					className="text-lg font-bold text-white tracking-wide"
					title="The flight recorder: replay what agents actually ran, touched, and changed — tool calls, prompts, and session summaries on one timeline."
				>
					🎬 Session Replay
				</h2>
				<p
					className="text-xs text-slate-400"
					title="Read-only proof surface over persisted activity. Includes the time-to-first-observation onboarding metric; empty state is a truthful zero with guidance."
				>
					The flight recorder for AI coding sessions — the demo, the audit
					trail, and the activation metric.{" "}
					<a
						className="text-cyan-400 underline"
						href="/dashboard/session-replay"
						title="Open the Session Replay page: chronological replay of tool calls, user prompts and session summaries"
					>
						Open Session Replay →
					</a>
				</p>
			</section>

			<section
				id="healer-cognition"
				className="scroll-mt-6 space-y-4"
				data-testid="section-healer-cognition"
				aria-label="Cognition and self-healing"
			>
				<h2
					className="text-lg font-bold text-white tracking-wide"
					title="Cognitive brain state and autonomous self-healing. Repairs are proposed and verified, never applied silently."
				>
					🧠 Cognition &amp; Self-Healing
				</h2>
				<p
					className="text-xs text-slate-400"
					title="CognitiveBrainDashboard shows brain/GraphRAG state; HealerDashboard watches build, test, and MCP health and isolates crash loops."
				>
					Cognitive brain dashboard and autonomous self-healing system. Each
					card handles loading, error (kernel down), and empty states.
				</p>
				<div
					className="rounded-xl border border-slate-800 bg-slate-900/40 p-4"
					title="Cognitive brain: GraphRAG entities, relations, and reasoning state"
					data-testid="brain-page-wrap"
				>
					<CognitiveBrainDashboard />
				</div>
				<div
					className="rounded-xl border border-slate-800 bg-slate-900/40 p-4"
					title="Self-healing: watches build/test/MCP telemetry, isolates crash loops, proposes verified repairs"
					data-testid="healer-page-wrap"
				>
					<HealerDashboard />
				</div>
			</section>
		</>
	);
}
