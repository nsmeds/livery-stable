# Build on the host's native platform and cross-compile for the target, so
# building amd64 images on an ARM Mac doesn't need emulation.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/livery-stable ./cmd
RUN mkdir -p /out/data

FROM alpine:3.24
WORKDIR /app
COPY --from=builder /out/livery-stable /usr/local/bin/livery-stable
# Holds uploads only when R2 isn't configured.
COPY --from=builder --chown=65532:65532 /out/data ./data
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["livery-stable"]
CMD ["--host", "0.0.0.0"]
