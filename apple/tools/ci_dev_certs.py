#!/usr/bin/env python3
"""Keeps the Apple Development certificates that the Apple workflow makes from piling up (see docs/APPLE.md, TestFlight).

Every GitHub macOS runner starts with an empty keychain, so each signed archive makes Xcode ask Apple for a new Apple
Development certificate through the App Store Connect API key. Apple allows only a few per account, and once they are
used up the archive fails with "Your account has reached the maximum number of certificates".

This only ever touches development certificates that the API key made: certificate type DEVELOPMENT or
IOS_DEVELOPMENT whose name says "Created via API". Distribution certificates and any certificate made by hand (in
Xcode, on the developer site, or by xtool with an Apple ID) are never revoked. Revoking a development certificate
doesn't touch builds already on TestFlight or the App Store.

  ci_dev_certs.py ids              print the IDs of the CI-made development certificates, one per line
  ci_dev_certs.py prune HOURS      revoke CI-made development certificates older than HOURS (a run's own is minutes old)
  ci_dev_certs.py revoke ID...     revoke these certificates, if they are CI-made development certificates

Every command first lists all the account's certificates (type, expiry, and the name of CI's own) to stderr, so the log shows what was
there. Needs ASC_KEY_ID, ASC_ISSUER_ID and ASC_KEY_P8 in the environment, and PyJWT and cryptography.
"""
import datetime
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from testflight_distribute import call, must  # noqa: E402  (same API key handling as the TestFlight step)

DEV_TYPES = {"DEVELOPMENT", "IOS_DEVELOPMENT"}
CI_MARK = "Created via API"
# Apple Development certificates last one year, and the API gives only the expiry, so age = 1 year - time left.
LIFETIME = datetime.timedelta(days=365)


def certificates():
    certs, path = [], "/certificates?limit=200&fields[certificates]=name,displayName,certificateType,expirationDate"
    while path:
        out = must("GET", path)
        certs += out["data"]
        nxt = out.get("links", {}).get("next")
        path = nxt.split("/v1", 1)[1] if nxt else None
    for c in certs:
        a = c["attributes"]
        name = a.get("name") if is_ci_dev(c) else "(not made by CI)"  # the log is public, and the others carry a person's name
        print(f"  {c['id']}  {a.get('certificateType')}  {name}  expires {a.get('expirationDate')}", file=sys.stderr)
    return certs


def is_ci_dev(c):
    a = c["attributes"]
    return a.get("certificateType") in DEV_TYPES and CI_MARK in (a.get("name") or "") + (a.get("displayName") or "")


def age(c):
    exp = datetime.datetime.fromisoformat(c["attributes"]["expirationDate"].replace("Z", "+00:00"))
    return LIFETIME - (exp - datetime.datetime.now(datetime.timezone.utc))


def revoke(c):
    status, out = call("DELETE", f"/certificates/{c['id']}")
    if status >= 300:
        print(f"::warning::could not revoke {c['id']} ({c['attributes'].get('name')}): {status} {str(out)[:300]}", file=sys.stderr)
    else:
        print(f"revoked {c['id']} ({c['attributes'].get('name')}, made {age(c)} ago)", file=sys.stderr)


def main():
    if len(sys.argv) < 2 or sys.argv[1] not in ("ids", "prune", "revoke"):
        sys.exit(__doc__)
    cmd = sys.argv[1]
    print("certificates on the account:", file=sys.stderr)
    ci = [c for c in certificates() if is_ci_dev(c)]
    if cmd == "ids":
        for c in ci:
            print(c["id"])
    elif cmd == "prune":
        limit = datetime.timedelta(hours=float(sys.argv[2]))
        old = [c for c in ci if age(c) > limit]
        print(f"{len(old)} CI-made development certificate(s) older than {limit} to revoke", file=sys.stderr)
        for c in old:
            revoke(c)
    else:
        wanted = set(sys.argv[2:])
        for c in ci:
            if c["id"] in wanted:
                revoke(c)


if __name__ == "__main__":
    main()
