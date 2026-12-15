# 0020. One group and tag import, shared by the wizard and the API

- **Status:** Accepted
- **Date:** 2026-12-14

## Context
Groups and tags were imported two ways, each with its own code: the admin
import wizard (`groups.import` and `tags.import` over the admin WebSocket, after
the preview endpoint has read the file) and the HTTP API
(`POST /api/v1/admin/import/groups` and `/tags`, with their deprecated `/api`
paths), which the admin pages no longer call. [0018](0018-one-talkgroup-import.md)
and [0019](0019-one-unit-import.md) made the talkgroup and unit imports one
shared step each.

Given the same file the API matched names with regard to case, so it created
`police` next to `Police` and `fire` next to `Fire`; stored labels longer than
the 64 characters the rest of Squelch allows; found a header only in the first
column, so a file headed `id,label` became labels `id`, `1`, `2`...; refused a
file with a stray quote; and didn't audit the import.

## Decision
`admin.ImportGroups` and `admin.ImportTags` (`backend/internal/admin/labelimport_apply.go`)
create the missing labels for both the wizard and the API: names matched without
regard to case, every label checked (non-blank, at most 64 characters) before
anything is written, then the audit line and the `groups.updated` or
`tags.updated` event.

The API reads its file with the wizard's parser, `admin.ParseLabelCSV`, and
keeps its reply (`inserted`, `skipped`, `failed`, and `message` for a file with
no labels). Rows the parser can't read count as failed.

## Consequences
One place to change how groups and tags are imported, and the API does what the
wizard does with the same file. A script that relied on case-differing labels
being created, on labels over 64 characters, or on a label column that wasn't
first being ignored sees different results. As with the other imports, a quoted
cell with no closing quote is read to the end of the file instead of refusing
the file with a 400.

The parser takes the first column headed label, name, group or tag whatever is
being imported, so a tag import of a file headed `group,tag` reads the group
column. The API now does the same as the wizard here.

A golden test (`handler/admin/imports/testdata/labelimport_golden.json`) runs
the same files through the API and the wizard, for groups and for tags.

## Alternatives considered
- **Keep the API's own rules and only move its code.** No change for API
  callers, but it would keep the bugs above and two sets of rules to maintain,
  after 0018 and 0019 chose the wizard's rules.
