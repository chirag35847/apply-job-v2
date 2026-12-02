FROM golang:1.25-bookworm AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/server .

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates curl fontconfig libfontconfig1 \
    && rm -rf /var/lib/apt/lists/*
# tectonic: a self-contained LaTeX engine that fetches packages on demand
# (from a CTAN-backed bundle) instead of needing a multi-GB texlive install,
# which keeps this image small for what's otherwise just a Go binary. The
# official installer script picks the wrong libc variant on arm64 (asks for
# a "gnu" build that isn't published, only "musl" is), so fetch that asset
# directly instead — a static musl binary runs fine on this glibc image too.
RUN set -eu; \
    arch="$(dpkg --print-architecture)"; \
    case "$arch" in \
      arm64) asset="tectonic-0.17.0-aarch64-unknown-linux-musl.tar.gz" ;; \
      amd64) asset="tectonic-0.17.0-x86_64-unknown-linux-musl.tar.gz" ;; \
      *) echo "unsupported architecture: $arch" >&2; exit 1 ;; \
    esac; \
    curl -fsSL -o /tmp/tectonic.tar.gz \
      "https://github.com/tectonic-typesetting/tectonic/releases/download/tectonic%400.17.0/${asset}"; \
    tar -xzf /tmp/tectonic.tar.gz -C /usr/local/bin tectonic; \
    rm /tmp/tectonic.tar.gz
# Pre-warm tectonic's package-bundle cache at build time by compiling the
# default resume here — otherwise the *first* compile at runtime has to
# fetch everything (fonts, style files) over the network and can take a
# couple of minutes. Baking the cache into the image means every container
# starts ready to compile instantly, matching the rest of this stack's
# "docker compose up and it just works" design.
COPY internal/resumeseed/default_resume.tex /tmp/warm/resume.tex
RUN cd /tmp/warm && tectonic resume.tex && rm -rf /tmp/warm
COPY --from=build /out/server /server
EXPOSE 8080
ENTRYPOINT ["/server"]
