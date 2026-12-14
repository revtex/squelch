"""Names a licence from its text, a POM's free-text name or a licence URL, for scripts/licences.py.

Each returns an SPDX id when the licence and its version are certain, a short description that
the allow list won't match when the licence is known but not allowed or its version isn't
clear, and None when nothing is stated. Guessing a version could let a licence in that isn't
allowed, so a name that isn't recognised exactly stays as it is (and so isn't allowed).
"""

import re

# Licences that add restrictions to a permissive one ("Apache 2.0 + Commons Clause") or name
# one only as a later change (BUSL's "Change License"): checked first, so the permissive part
# can't make them look allowed.
RESTRICTIVE = [
    ("Business Source License", "BUSL-1.1"), ("Commons Clause", "Commons-Clause"),
    ("Server Side Public License", "SSPL-1.0"), ("Elastic License", "Elastic-2.0"),
    ("PolyForm", "PolyForm"), ("Confluent Community License", "Confluent-Community"),
]
# Phrases that identify a licence file's text, checked in order after RESTRICTIVE.
LICENCE_TEXTS = [
    ("GNU LESSER GENERAL PUBLIC LICENSE", "LGPL"), ("GNU AFFERO GENERAL PUBLIC LICENSE", "AGPL"),
    ("GNU GENERAL PUBLIC LICENSE", "GPL"), ("Apache License Version 2.0", "Apache-2.0"),
    ("Apache License, Version 2.0", "Apache-2.0"), ("Apache License", "Apache (version not clear)"),
    ("Mozilla Public License Version 2.0", "MPL-2.0"), ("Mozilla Public License, v. 2.0", "MPL-2.0"),
    ("Mozilla Public License", "MPL (version not clear)"), ("free and unencumbered software", "Unlicense"),
    ("Permission is hereby granted, free of charge", "MIT"), ("Neither the name", "BSD-3-Clause"),
    ("Redistribution and use in source and binary forms", "BSD-2-Clause"),
    ("with or without fee is hereby granted, provided that", "ISC"),
    ("with or without fee is hereby granted", "0BSD"),
]
SPDX_IDS = [
    "0BSD", "Apache-2.0", "BlueOak-1.0.0", "BSD-2-Clause", "BSD-3-Clause", "BSL-1.0", "CC0-1.0", "CC-BY-4.0",
    "CDDL-1.0", "CDDL-1.1", "EPL-1.0", "EPL-2.0", "ISC", "MIT", "MIT-0", "MPL-1.1", "MPL-2.0", "OFL-1.1",
    "PSF-2.0", "Python-2.0", "Unicode-3.0", "Unicode-DFS-2016", "Unlicense", "Zlib",
]
# POM licence names are free text. Each pattern must match the whole name, lowercased, with
# punctuation turned to spaces ("Apache License, Version 2.0" is "apache license version 2.0").
POM_NAMES = [
    (r"(the )?(apache( software)?( license)?|asl)( version| v)? ?2(\.0)?", "Apache-2.0"),
    (r"(the )?mit( license)?( mit)?", "MIT"), (r"(the )?mit no attribution( license)?", "MIT-0"),
    (r"(the |new |revised )?bsd( license)?|(the )?bsd ?3 ?clause( license)?|3 clause bsd( license)?", "BSD-3-Clause"),
    (r"eclipse distribution license( v)?( 1\.0)?|edl 1\.0", "BSD-3-Clause"),
    (r"(the )?(simplified )?bsd ?2 ?clause( license)?|2 clause bsd( license)?|simplified bsd( license)?", "BSD-2-Clause"),
    (r"(mozilla public license|mpl)( version| v)? ?2(\.0)?", "MPL-2.0"),
    (r"(eclipse public license|epl)( version| v)? ?2(\.0)?", "EPL-2.0"),
    (r"(eclipse public license|epl)( version| v)? ?1(\.0)?", "EPL-1.0"),
    (r"(the )?unlicense", "Unlicense"), (r"cc0( 1\.0)?( universal)?|public domain", "CC0-1.0"),
    (r"(the )?isc( license)?", "ISC"), (r"(the )?zlib( license)?|zlib libpng( license)?", "Zlib"),
    (r"(boost software license|bsl)( version)? ?1(\.0)?", "BSL-1.0"),
    (r"unicode license v3|unicode 3\.0", "Unicode-3.0"),
]
# Licence URLs that name one licence and version.
URIS = [
    (r"apache\.org/licenses/license-2\.0", "Apache-2.0"), (r"mozilla\.org/(en-us/)?mpl/2\.0", "MPL-2.0"),
    (r"eclipse\.org/legal/epl-2\.0", "EPL-2.0"), (r"unlicense\.org", "Unlicense"),
]


def spdx_id(name):
    """The SPDX id a name spells exactly, ignoring case, or None."""
    return next((spdx for spdx in SPDX_IDS if spdx.lower() == name.strip().lower()), None)


def from_text(text):
    """The licence a licence file's text states (its whitespace already collapsed)."""
    lowered = text.lower()
    return next((spdx for phrase, spdx in RESTRICTIVE + LICENCE_TEXTS if phrase.lower() in lowered), None)


def from_pom_name(name):
    """The SPDX id for a POM's licence name, or the name itself when it isn't certain."""
    restricted = next((spdx for phrase, spdx in RESTRICTIVE if phrase.lower() in name.lower()), None)
    plain = " ".join(re.sub(r"[^\w.+]+", " ", name.lower()).split())
    known = next((spdx for pattern, spdx in POM_NAMES if re.fullmatch(pattern, plain)), None)
    return restricted or spdx_id(name) or known or name.strip()


def from_uri(uri):
    """The licence a URL names (opensource.org and spdx.org pages by their id), or None."""
    lowered = uri.lower()
    known = next((spdx for pattern, spdx in URIS if re.search(pattern, lowered)), None)
    page = re.search(r"(?:opensource\.org/licenses?|spdx\.org/licenses)/([\w.+-]+?)(?:\.html|\.php)?/?$", lowered)
    return known or (spdx_id(page.group(1)) if page else None)
