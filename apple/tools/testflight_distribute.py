#!/usr/bin/env python3
"""Hands a build just uploaded to TestFlight to every tester group (see docs/APPLE.md, TestFlight).

Run by the Apple workflow after the upload, with the App Store Connect API key in the environment
(ASC_KEY_ID, ASC_ISSUER_ID, ASC_KEY_P8) and the build number as the first argument (add --external to give it to the external groups too). It waits for App Store Connect
to finish processing the build, gives it the export compliance answer the person gave for the builds before it (it
never answers on its own: with no earlier answer it stops and says so), adds it to every internal beta group, and,
only with --external, to the external groups too, submitting it to Beta App Review for them. External testers are
emailed for each build they get, so they get one only when the person asks. Needs PyJWT and cryptography (pip install pyjwt cryptography).
"""
import json
import os
import sys
import time
import urllib.error
import urllib.request

import jwt

API = "https://api.appstoreconnect.apple.com/v1"
BUNDLE = "app.styli.ink"


def token():
    now = int(time.time())
    return jwt.encode({"iss": os.environ["ASC_ISSUER_ID"], "iat": now, "exp": now + 1200, "aud": "appstoreconnect-v1"},
                      os.environ["ASC_KEY_P8"], algorithm="ES256", headers={"kid": os.environ["ASC_KEY_ID"], "typ": "JWT"})


def call(method, path, body=None):
    """Returns (status, parsed JSON or None). Errors come back as their status, not as exceptions."""
    req = urllib.request.Request(API + path, method=method, data=None if body is None else json.dumps(body).encode(),
                                 headers={"Authorization": "Bearer " + token(), "Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=60) as r:
            raw = r.read()
            return r.status, json.loads(raw) if raw else None
    except urllib.error.HTTPError as e:
        raw = e.read()
        try:
            return e.code, json.loads(raw)
        except ValueError:
            return e.code, {"raw": raw.decode(errors="replace")}


def must(method, path, body=None):
    status, out = call(method, path, body)
    if status >= 300:
        sys.exit(f"{method} {path} answered {status}: {json.dumps(out)[:500]}")
    return out


def main():
    number = sys.argv[1]
    give_external = "--external" in sys.argv[2:]
    apps = must("GET", f"/apps?filter[bundleId]={BUNDLE}")["data"]
    if not apps:
        sys.exit(f"no app with the bundle ID {BUNDLE} in App Store Connect")
    app = apps[0]["id"]

    # Processing usually takes 5 to 15 minutes; give it 45.
    build = None
    for _ in range(90):
        found = must("GET", f"/builds?filter[app]={app}&filter[version]={number}&limit=1")["data"]
        if found and found[0]["attributes"].get("processingState") == "VALID":
            build = found[0]
            break
        if found and found[0]["attributes"].get("processingState") in ("FAILED", "INVALID"):
            sys.exit(f"App Store Connect could not process build {number}: {found[0]['attributes'].get('processingState')}")
        time.sleep(30)
    if build is None:
        sys.exit(f"build {number} was not processed within 45 minutes")
    bid = build["id"]
    print(f"build {number} is processed ({bid})")

    # Export compliance: the person's own answer from an earlier build, carried over.
    if build["attributes"].get("usesNonExemptEncryption") is None:
        earlier = must("GET", f"/builds?filter[app]={app}&filter[processingState]=VALID&sort=-uploadedDate&limit=20")["data"]
        answers = [b["attributes"]["usesNonExemptEncryption"] for b in earlier
                   if b["id"] != bid and b["attributes"].get("usesNonExemptEncryption") is not None]
        if not answers:
            sys.exit("no earlier build has an export compliance answer: answer it once in App Store Connect, then run this again")
        must("PATCH", f"/builds/{bid}", {"data": {"type": "builds", "id": bid, "attributes": {"usesNonExemptEncryption": answers[0]}}})
        print("export compliance: the same answer as the build before")

    groups = must("GET", f"/apps/{app}/betaGroups?limit=50")["data"]
    external = False
    for g in groups:
        name, internal = g["attributes"].get("name"), g["attributes"].get("isInternalGroup")
        if not internal and not give_external:
            print(f"external group {name}: not given this build (run the Apple workflow by hand with the external box ticked)")
            continue
        status, out = call("POST", f"/betaGroups/{g['id']}/relationships/builds", {"data": [{"type": "builds", "id": bid}]})
        if status < 300:
            print(f"added to {'internal' if internal else 'external'} group {name}")
            external = external or not internal
        elif internal and status == 422:
            print(f"internal group {name} gets every build by itself (automatic distribution)")
        else:
            # An internal group set to get every build by itself refuses a build added by hand: that is fine.
            print(f"::warning::group {name} did not take the build ({status}): {json.dumps(out)[:300]}")
    if external:
        status, out = call("POST", "/betaAppReviewSubmissions",
                           {"data": {"type": "betaAppReviewSubmissions", "relationships": {"build": {"data": {"type": "builds", "id": bid}}}}})
        codes = [e.get("code", "") for e in (out or {}).get("errors", [])] if status >= 300 else []
        if status < 300:
            print("submitted to Beta App Review for the external testers")
        elif any("ANOTHER_BUILD_IN_REVIEW" in c for c in codes):
            print("Beta App Review is busy with an earlier build; the next build after it is reviewed gets submitted")
        else:
            print(f"::warning::Beta App Review submission answered {status}: {json.dumps(out)[:300]}")


if __name__ == "__main__":
    main()
