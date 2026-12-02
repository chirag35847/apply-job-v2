#!/bin/bash
set -e

export DISPLAY=:99

# Docker's restart policy reuses this container's writable filesystem (only
# --force-recreate gets a clean one), so a stale lock from Xvfb's *previous*
# run — e.g. after Chrome itself crashed and took the whole script down with
# it — would otherwise make every subsequent restart fail identically,
# forever. Clear it before starting.
rm -f /tmp/.X99-lock /tmp/.X11-unix/X99

# Virtual display so Chrome has somewhere to render even though we're headless-to-the-host.
Xvfb :99 -screen 0 1600x900x24 -ac &
sleep 1

# A window manager, so Chrome's child popup windows (native <select>
# dropdowns, context menus) get positioned and sized correctly. Without one,
# there's nothing to constrain these — they're genuinely separate X11
# windows on Linux, not drawn inside Chrome's own canvas — and they can
# render oversized, spilling across the whole virtual screen (observed with
# a long country-picker dropdown). fluxbox is minimal and headless-friendly.
fluxbox &
sleep 1

# VNC server exposing that display.
x11vnc -display :99 -nopw -forever -shared -rfbport 5900 -quiet &
sleep 1

# Web-based VNC client (noVNC) so the frontend can embed the browser via an iframe,
# letting the user complete LinkedIn login (incl. 2FA/captcha) by hand.
websockify --web=/usr/share/novnc 6080 localhost:5900 &
sleep 1

# Raw TCP relay so the backend container (on the docker network) can reach
# DevTools: 9223 here forwards every byte, HTTP and the WebSocket upgrade
# alike, straight to Chrome's loopback-only 9222.
socat TCP-LISTEN:9223,fork,reuseaddr TCP:127.0.0.1:9222 &

# Chrome itself. Recent Chrome versions refuse to bind the DevTools port to
# anything but loopback regardless of --remote-debugging-address, so it only
# listens on 127.0.0.1:9222 inside this container.
#
# Run it in a restart loop rather than a single `wait`: if Chrome crashes on
# its own (OOM, a renderer dying, etc.) we want it relaunched against the
# same still-running X session and the same profile, not have that take
# down Xvfb/x11vnc/socat and restart the whole container — which is exactly
# what produced the stale-lock problem above in the first place.
while true; do
  # Same reasoning as the X11 lock above: a lock left over from a prior
  # Chrome process in this same profile would otherwise make the relaunch
  # refuse to start, thinking another instance still owns it.
  rm -f /data/chrome-profile/Singleton*

  chromium \
    --remote-debugging-port=9222 \
    --no-sandbox \
    --disable-gpu \
    --disable-dev-shm-usage \
    --user-data-dir=/data/chrome-profile \
    --window-size=1600,900 \
    --window-position=0,0 \
    --no-first-run \
    --no-default-browser-check \
    about:blank || true
  echo "chromium exited unexpectedly; restarting in 2s..."
  sleep 2
done
