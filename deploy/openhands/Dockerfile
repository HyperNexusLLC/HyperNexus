# OpenHands + TormentNexus Combined Docker Image
# Build: docker build -t tormentnexus-openhands:latest -f deploy/openhands/Dockerfile .
# Run:   docker compose -f deploy/openhands/docker-compose.yml up

FROM ghcr.io/all-hands-ai/openhands:latest AS openhands-base
ARG NEXUS_CORE_IMAGE=tormentnexus-core:latest
FROM ${NEXUS_CORE_IMAGE} AS nexus-base

FROM openhands-base

# Copy the kernel from the Nexus base image
COPY --from=nexus-base /app/nexus /usr/local/bin/nexus

# Install TN OpenHands plugin
COPY deploy/openhands/plugins/ /home/openhands/.openhands/plugins/
COPY npm/@nexus/openhands/ /opt/nexus-openhands/

# Pre-configure TN MCP server
RUN mkdir -p /home/openhands/.openhands/microagents && \
    echo '{"mcpServers":{"nexus":{"command":"nexus","args":["mcp"],"env":{"NEXUS_WORKSPACE_ROOT":"/opt/workspace_base"},"type":"stdio","lifecycle":"eager"}}}' \
    > /home/openhands/.openhands/mcp.json

# Copy microagent
COPY npm/@nexus/openhands/microagent.md /home/openhands/.openhands/microagents/nexus.md

# TN data volume
VOLUME ["/data/tormentnexus"]

EXPOSE 7778 3000
