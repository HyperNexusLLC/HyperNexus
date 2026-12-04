FROM golang:1.25-alpine AS builder

WORKDIR /build

# Copy go mod files
COPY go/go.mod go/go.sum ./
RUN go mod download

# Copy source code
COPY go/ .

# Build binary
ARG HN_EDITION=hypernexus
RUN case "$HN_EDITION" in \
      hypernexus|corporate) edition_tags="" ;; \
      tormentnexus) edition_tags="-tags=tormentnexus" ;; \
      *) echo "Invalid HN_EDITION: $HN_EDITION" >&2; exit 1 ;; \
    esac && CGO_ENABLED=0 GOOS=linux go build $edition_tags -buildvcs=false -ldflags="-s -w" -o nexus ./cmd/nexus

# Runtime image
FROM alpine:3.19

RUN apk --no-cache add ca-certificates tzdata

WORKDIR /app

# Copy binary from builder
COPY --from=builder /build/nexus .

# Expose port
EXPOSE 7778

# Health check
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- http://localhost:7778/health || exit 1

# Run
ENTRYPOINT ["./nexus"]
CMD ["serve"]
