# 0019. One unit import, shared by the wizard and the API

- **Status:** Accepted
- **Date:** 2026-12-14

## Context
Units were imported two ways, each with its own code: the admin import wizard
(`units.import` over the admin WebSocket, after the preview endpoint has read
the file) and the HTTP API (`POST /api/v1/admin/import/units` and its deprecated
`/api` path), which the admin pages no longer call. [0018](0018-one-talkgroup-import.md)
made the talkgroup import one shared step; the unit import had drifted the same
way.

Given the same file the API saved negative unit IDs, never changed a unit's
order in overwrite mode, let the last row for a unit win (and that only for the
label: the order stayed the first row's), refused header names the wizard reads
(`id`, `alpha tag`), counted an unchanged unit as updated, and neither audited
the import nor told admin pages about it.

## Decision
`admin.ImportUnits` (`backend/internal/admin/unitimport_apply.go`) applies parsed
rows to a System for both the wizard and the API, with the same modes as the
talkgroup import (fill, overwrite, skip; `admin.ImportTarget` and
`admin.ImportResult` in `import_apply.go` are shared by both): the first row for
a unit wins, a blank cell leaves a field alone, and a finished import is audited
and admin pages are told.

The API reads its file with the wizard's parser, `admin.ParseUnitCSV`, and keeps
its own modes (overwrite, the default, and skip), form fields and reply
(`inserted`, `updated`, `skipped`, `failed`). Rows the parser can't read,
negative unit IDs among them, count as failed.

## Consequences
One place to change how units are imported, and the API does what the wizard
does with the same file. A script that relied on overwrite keeping the stored
order, on the last row for a unit winning, or on importing negative unit IDs
sees different results; an identical row now counts as skipped rather than
updated. As with talkgroups, a quoted cell with no closing quote is read to the
end of the file instead of refusing the file with a 400.

A golden test (`handler/admin/imports/testdata/unitimport_golden.json`) runs the
same files through the API in both its modes and the wizard in both of its.

## Alternatives considered
- **Keep the API's own rules and only move its code.** No change for API
  callers, but it would keep the bugs above and two sets of rules to maintain,
  after 0018 chose the wizard's rules for talkgroups.
