# 0013. The container image stays on Alpine and runs as a non-root user

- **Status:** Accepted
- **Date:** 2026-12-14

## Context
The project standard's Docker add-on builds a distroless image that runs as a
non-root `USER`, with every base image pinned by digest. Squelch transcodes
audio with FFmpeg at run time, and distroless images have no package manager
and no FFmpeg. Squelch's image also started as root, so its entrypoint could
take ownership of the mounted data folders, then dropped to `appuser` with
su-exec.

## Decision
The runtime image stays on Alpine, which packages FFmpeg. Every base image is
pinned by digest and changes only on purpose. The image runs as `USER appuser`
(uid 1001) from the start: the image creates `/data` owned by that user, and
the entrypoint no longer changes ownership or drops privileges. Distroless is
the one recorded exception to the add-on.

## Consequences
The process never runs as root inside the container, and base images can't
change under a rebuild. The cost: a bind-mounted host folder must be writable
by uid 1001. Folders an earlier image started on already belong to 1001,
because the old entrypoint gave them away; a new or restored folder needs a
`chown` first, which the README, the deployment guide and the changelog say. The image is larger than distroless and carries a shell and busybox.

## Alternatives considered
- **Distroless with a static FFmpeg copied in.** Keeps the add-on's base, but
  a static FFmpeg build is a large binary from outside any package archive,
  updated by hand, with no security feed.
- **Keep starting as root and dropping with su-exec.** Needs no change for
  existing installs, but root inside the container for every start, and a
  second exception to record.
