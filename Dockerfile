FROM --platform=$BUILDPLATFORM golang:1.26-bookworm AS build
WORKDIR /src
COPY src/ ./
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=linux GOARCH="$TARGETARCH" go build -trimpath -ldflags="-s -w" -o /out/laniptv .

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates ffmpeg \
    && rm -rf /var/lib/apt/lists/* \
    && install -d -m 0700 -o 10001 -g 10001 /data
COPY --from=build /out/laniptv /usr/local/bin/laniptv
USER 10001:10001
EXPOSE 18787/tcp
VOLUME ["/data"]
ENTRYPOINT ["/usr/local/bin/laniptv", "-docker", "-data", "/data"]
