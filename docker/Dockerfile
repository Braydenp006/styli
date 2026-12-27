# Build on the build host's native platform, then cross-compile to $TARGETOS/$TARGETARCH.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.Version=$VERSION" -o /styli ./cmd/styli

# Runs as uid 10001 with only /data writable, so the container can be read-only.
FROM alpine:3.23
RUN adduser -D -H -u 10001 styli && install -d -m 0700 -o styli -g styli /data /data/vault /data/config /data/index
COPY --from=build /styli /usr/local/bin/styli
USER styli
VOLUME /data
EXPOSE 7878 7879
HEALTHCHECK --start-period=30s CMD wget -q --no-check-certificate -O /dev/null https://localhost:7878/ || exit 1
ENTRYPOINT ["styli"]
CMD ["serve", "--vault", "/data/vault", "--config", "/data/config", "--data", "/data/index", "--addr", "0.0.0.0:7878"]
