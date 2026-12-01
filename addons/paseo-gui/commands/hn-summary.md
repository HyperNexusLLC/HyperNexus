# hn-summary

Persist a session summary to HyperNexus L2 and hand off to the next session. Summarize goals, decisions, failures, and next steps; store via add_memory (tags: system:session_summary, topic) and write the handoff via POST /api/agent-memory/handoff. Keep it under 2000 chars.