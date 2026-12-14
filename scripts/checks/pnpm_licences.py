"""Checks the licences of the front end's shipped packages, as scripts/licences.py does for npm.

scripts/licences.py reads npm's package-lock.json; frontend/ uses pnpm, which has none. This
reads `pnpm licenses list --prod --json` on stdin instead and applies the same allow list
(scripts/licences.py's ALLOWED plus scripts/licences-allow.txt).
"""

import json
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent.parent))
import licences  # noqa: E402  (the starter's licence rules, one directory up)


def main():
    by_licence = json.load(sys.stdin)
    packages = [(entry["name"], ",".join(entry.get("versions", [])), licence)
                for licence, entries in by_licence.items() for entry in entries]
    allowed_licences, accepted = licences.allow_list()
    bad = [p for p in packages if p[0] not in accepted and not licences.allowed(p[2], allowed_licences)]
    for name, version, licence in bad:
        print(f"{name} {version}: {licence or 'no licence stated'}")
    if bad:
        print("These licences are not allowed. Replace the package, or allow it in "
              "scripts/licences-allow.txt with a comment saying why.")
        return 1
    print(f"{len(packages)} dependencies, all licences allowed")
    return 0


if __name__ == "__main__":
    sys.exit(main())
