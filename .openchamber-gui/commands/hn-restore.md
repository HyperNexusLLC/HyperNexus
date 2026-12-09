# hn-restore

Restore the last HyperNexus handoff (goal + next steps) into the session. Usage: hn-restore [artifact-id]. Reads via POST /api/agent-memory/pickup (empty body restores the latest). If no handoff exists, say so plainly — never invent one.