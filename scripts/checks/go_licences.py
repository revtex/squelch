"""Checks the licences of the Go modules, as scripts/licences.py does, with the module in backend/.

scripts/licences.py reads both the Go module and scripts/licences-allow.txt from one root folder.
Squelch's go.mod is in backend/ while the allow list is at the top, so this reads the allow list
from the top first, then lists the modules from backend/.
"""

import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent.parent))
import licences  # noqa: E402  (the starter's licence rules, one directory up)


def main():
    allowed_licences, accepted = licences.allow_list()
    licences.ROOT = licences.ROOT / "backend"
    packages = licences.go_packages()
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
