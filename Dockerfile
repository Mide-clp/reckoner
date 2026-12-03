# Half-Life: one image, the Go core with the recording sets baked in.
# The web app is added here when its design lands.
ARG GO_VERSION=1.25
FROM golang:${GO_VERSION}-alpine AS build
WORKDIR /src
COPY platform/go.mod platform/go.sum platform/
COPY core/go.mod core/go.sum core/
RUN cd core && go mod download
COPY platform/ platform/
COPY core/ core/
ARG BINARY=half-life
RUN cd core && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./cmd/${BINARY}

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 app
WORKDIR /app/core
COPY --from=build /out/app /app/core/app
COPY fixtures/ /app/fixtures/
USER app
# everything the app writes goes under DATA_DIR (bind-mounted by compose);
# no key is ever baked into the image
ENV HALFLIFE_ADDR=:8802 HALFLIFE_FIXTURES=/app/fixtures HALFLIFE_WEB=/app/web/build DATA_DIR=/data KEYS_DIR=/data/keys
EXPOSE 8802
HEALTHCHECK --interval=15s --timeout=3s --start-period=60s CMD wget -qO- http://127.0.0.1:8802/healthz >/dev/null || exit 1
ENTRYPOINT ["/app/core/app"]
CMD ["serve"]
