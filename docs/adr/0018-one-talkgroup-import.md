# 0018. One talkgroup import, shared by the wizard and the API

- **Status:** Accepted
- **Date:** 2026-12-14

## Context
Talkgroups were imported three ways, each with its own code: the admin import
wizard (`talkgroups.import` over the admin WebSocket, after the preview
endpoint has read the file), the HTTP API (`POST /api/v1/admin/import/talkgroups`
and its deprecated `/api` path), and RadioReference enrichment
(`radioreference.apply`). The admin pages stopped calling the last two when the
import wizard took over every import, including RadioReference files; the API
is still documented for scripts.

The API's copy had drifted from the wizard's. Given the same file it read a
frequency in MHz as nothing, created `police` next to an existing `Police`, and
in overwrite mode cleared every field whose cell was blank, so a RadioReference
file (which has no colour, frequency or order columns) wiped those fields. It
stored LED colours the scanner can't show, let the last row for a talkgroup win,
and neither audited the import nor told admin pages and listeners about it.

The talkgroup import API is Squelch's own. rdio-scanner compatibility covers the
upload API only (`.github/CONVENTIONS.md`, Security Rule 2), and the wizard's
parser reads rdio-scanner's CSV columns as the API did.

## Decision
`admin.ImportTalkgroups` (`backend/internal/admin/tgimport_apply.go`) applies
parsed rows to a System for both the wizard and the API: groups and tags matched
without regard to case and created when missing, the first row for a talkgroup
winning, LED colours checked, then the audit line, the admin events and a new
configuration for listeners. Its modes are fill (only fields empty today),
overwrite (every field the file has; blank cells leave a field alone) and skip
(leave existing talkgroups as they are).

The API reads its file with the wizard's parser, `admin.ParseTalkgroupCSV`, and
keeps its own modes (overwrite, the default, and skip), form fields and reply
(`inserted`, `updated`, `skipped`, `failed`). Rows the parser can't read, an LED
colour the scanner doesn't show among them, count as failed.

`radioreference.apply`, which nothing called, is removed.

## Consequences
One place to change how talkgroups are imported, and the API does what the
wizard does with the same file. A script that relied on overwrite clearing
fields with blank cells, on numeric `tag_id` and `group_id` columns (or columns
4 and 5 of a headerless file read as row IDs), or on the last row for a
talkgroup winning, sees different results. An identical row now counts as
skipped rather than updated. The parser is lenient about stray quotes, as
RadioReference descriptions need, so a quoted cell with no closing quote is read
to the end of the file instead of refusing it with a 400.

A golden test (`handler/admin/imports/testdata/tgimport_golden.json`) runs the
same files through the API in both its modes and the wizard in both of its.

## Alternatives considered
- **Keep the API's own rules and only move its code.** No change for API
  callers, but it would keep the bugs above and two sets of rules to maintain.
- **Keep `radioreference.apply` and move it onto the shared step.** It had no
  caller, and the wizard covers RadioReference files with its own preview.
