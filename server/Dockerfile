# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/telegent ./cmd/telegent \
 && mkdir -p /out/data

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 telegent
COPY --from=build /out/telegent /usr/local/bin/telegent
COPY --from=build --chown=telegent:telegent /out/data /data
USER telegent
ENV PORT=8080 SQLITE_PATH=/data/telegent.db
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --retries=5 CMD wget -qO- http://127.0.0.1:8080/readyz || exit 1
ENTRYPOINT ["telegent"]
