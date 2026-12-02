FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
    chromium \
    xvfb \
    x11vnc \
    novnc \
    websockify \
    socat \
    fonts-liberation \
    dbus-x11 \
    ca-certificates \
    curl \
    fluxbox \
    && rm -rf /var/lib/apt/lists/*

RUN mkdir -p /data/chrome-profile
VOLUME ["/data/chrome-profile"]

COPY start.sh /start.sh
RUN chmod +x /start.sh

EXPOSE 9223 6080

ENTRYPOINT ["/start.sh"]
