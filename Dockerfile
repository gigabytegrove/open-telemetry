FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go test -buildvcs=false ./... && \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -buildvcs=false -trimpath -ldflags="-s -w" -o /out/open-telemetry . && \
    mkdir -p /out/data && chmod 0700 /out/data
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/open-telemetry /open-telemetry
COPY --from=build --chown=10001:10001 /out/data /data
USER 10001:10001
EXPOSE 8796
VOLUME ["/data"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/open-telemetry","healthcheck"]
ENTRYPOINT ["/open-telemetry"]

