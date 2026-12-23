# MediaWarp (personal patch fork)

> **Fork notice (updated 2026-12-23)**: The official repository is https://github.com/AkimioJR/MediaWarp by the original author AkimioJR. This fork is only a personal patch for my own use: on 2026-12-16 the upstream repository became inaccessible (404; later confirmed to be an issue with the author's GitHub account, not a deletion — the author has filed a ticket with GitHub), so I kept a copy to preserve the code and merged an Audio strm direct-link fix. This is not an official release and not a continuation of the project; please use the official version once upstream is back. License: see LICENSE (modified AGPL-3.0, non-commercial use only).

MediaWarp is a reverse proxy placed in front of EmbyServer / Jellyfin / FN-TV. It rewrites media server responses to enable special features, most importantly **302 redirects for HTTP strm files** so playback traffic goes directly from the client to the cloud-drive CDN instead of relaying through your NAS.

## What this fork changes

1. **Audio strm direct links**: the stream handler now matches `/Audio/.../stream` in addition to `/Videos/.../stream`, and PlaybackInfo rewriting preserves the Audio path segment. Previously audio strm requests fell through and timed out (502 after ~45s).
2. **Fallback proxying**: if no MediaSource matches, the request is reverse-proxied upstream instead of returning an empty response.
3. **Case-insensitive `MediaSourceId`** query parameter.
4. **Clients that omit `MediaSourceId`**: some music clients request `/Audio/{itemId}/stream` without the parameter. The handler now falls back to the item ID in the path for source matching, so these clients also get 302 direct links instead of NAS-relayed streams.

## Configuration note

When using MediaWarp in front of a music Emby, `http_strm.prefix_list` must include your music strm prefix (for example `/media/smartstrm`); otherwise Audio requests are only proxied, not redirected.

## Build

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -o MediaWarp .
```

Or use the Dockerfile under `docker/`.

## Documentation

The full documentation is currently in Chinese: see [README.md](README.md) and `docs/`.
