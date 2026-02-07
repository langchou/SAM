# Build stage
FROM golang:1.24-alpine AS builder

RUN apk add --no-cache git ca-certificates

WORKDIR /build

# Cache dependencies.
COPY go.mod go.sum ./
RUN go mod download

# Copy source and build.
COPY . .
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -ldflags="-s -w" -o sam ./cmd/sam

# Runtime stage
FROM gcr.io/distroless/static-debian12

COPY --from=builder /build/sam /sam
COPY --from=builder /build/migrations /migrations

EXPOSE 8080

ENTRYPOINT ["/sam"]
