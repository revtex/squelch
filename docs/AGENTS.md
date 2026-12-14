# docs

## Purpose

Squelch's tracked documentation: the user guides, the design records an agent and a contributor work from, and the project standard.

## Ownership

User guides, for people running Squelch (rules in `.github/conventions/docs.md`):

- `listener-guide.md`: the listening screen: modes, selection, search, bookmarks, sharing, background audio.
- `admin-guide.md`: every admin dashboard screen, panel by panel.
- `deployment-guide.md`: installing (Docker or the binary), upgrading, backups, the data folder, reverse proxies, HTTPS, encrypting secrets.
- `recorder-guide.md`: pointing each supported recorder at Squelch.
- `tr-mqtt-guide.md`: the live Trunk Recorder dashboard through trunk-recorder's MQTT status plugin.
- `troubleshooting.md`: what to check when calls stop arriving, playback fails or an upgrade goes wrong.

Design records, for whoever changes the code:

- `architecture.md`: the Components table (checked by `scripts/architecture.py`), the main flows, and Decisions with the debt against the table.
- `features.md`: rdio-scanner's features, each marked done, partial, missing or won't do.
- `adr/`: Architecture Decision Records, numbered and append-only; `adr/README.md` has the format and the index.
- `research/`: research notes from primary sources, which ADRs cite as evidence (`geoip-database-licensing.md`, `ios-background-audio.md`).
- `STANDARD.md`: a copy of the project standard; updated by copying the starter's newer version, never edited here.

## Local Contracts

- User guides match the code exactly: flags, environment variables, paths, ports and URLs as the code spells them.
- A committed ADR is never rewritten or renumbered: a changed decision gets a new ADR that supersedes it, and the old one is marked superseded. Every ADR is listed in `adr/README.md`.
- The Components table changes in the same change as the design it describes.
- `docs/plans/` is local-only and gitignored: no tracked file links into it.

## Work Guidance

- `.github/conventions/docs.md` covers audience, structure and wording for both kinds of doc.
- A user-visible change updates the guide that describes it in the same change.
- `scripts/trend.py --record VERSION` adds `quality-trend.md` here at each release.

## Verification

- `scripts/check.sh` (the architecture step reads `architecture.md`).

## Child DOX Index

None.
