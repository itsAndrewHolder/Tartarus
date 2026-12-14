#!/bin/sh
# scripts/sign-loosening.sh (CP 8.11a): Andrew signs loosening-ledger entries
# with his own SSH key. Agents never run this: they stage unsigned entries in
# docs/loosening-ledger.json, and scripts/strictness-check.sh fails until
# Andrew has signed them.
#
# Usage:
#   scripts/sign-loosening.sh <id> [--key <private key>] [--root <dir>]
#   scripts/sign-loosening.sh --all [--key <private key>] [--root <dir>]
#
#   <id>    one entry, e.g. L-002
#   --all   every entry that has no signature yet
#   --key   default ~/.ssh/id_ed25519 (a key held by ssh-agent works too:
#           pass its .pub file)
#   --root  repository holding docs/loosening-ledger.json (default: this
#           script's repo)
#
# Prints the exact bytes being signed for each entry (canonical JSON of the
# entry without "signature", sort_keys, no spaces, ASCII, one newline), signs
# them all in one `ssh-keygen -Y sign -n tartarus-loosening` call (one
# passphrase prompt), and writes the armored signatures back into the ledger
# in one atomic rename, after checking each new signature against
# docs/allowed_signers (principal andrew), so a wrong key fails here. Refuses an entry that already has a signature (a
# changed signed entry needs Andrew to look at the change and remove the old
# signature by hand) and a malformed entry. Never prints or copies the key.
#
# Exit: 0 signed; 1 refused or ssh-keygen failed (ledger unchanged); 2 usage.
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
DEFAULT_ROOT=$(CDPATH='' cd -- "$SCRIPT_DIR/.." && pwd)

command -v python3 >/dev/null 2>&1 || {
    printf 'sign-loosening: python3 is required\n' >&2
    exit 2
}
command -v ssh-keygen >/dev/null 2>&1 || {
    printf 'sign-loosening: ssh-keygen is required\n' >&2
    exit 2
}

exec python3 -I - "$DEFAULT_ROOT" "$@" <<'PY'
import argparse
import json
import os
import re
import subprocess
import sys
import tempfile

NAMESPACE = "tartarus-loosening"
LEDGER_REL = "docs/loosening-ledger.json"
SIGNERS_REL = "docs/allowed_signers"
PRINCIPAL = "andrew"
KINDS = "abcdefghijk"
FIELDS = {"id", "date", "checkpoint", "what", "kind", "paths", "reason",
          "expires_after", "expires_date", "signature"}
ITEM_RE = re.compile(r"^(\S+?):(\d+) (.+)$")


def canonical(entry):
    body = dict((k, v) for k, v in entry.items() if k != "signature")
    return (json.dumps(body, sort_keys=True, separators=(",", ":"), ensure_ascii=True) + "\n").encode("ascii")


def problems(e):
    bad = []
    if not isinstance(e.get("id"), str) or not re.fullmatch(r"L-[0-9]{3}", e["id"]):
        bad.append("id")
    if set(e) - FIELDS:
        bad.append("unknown fields")
    for field in ("date", "checkpoint", "what", "reason"):
        if not isinstance(e.get(field), str) or not e[field].strip():
            bad.append(field)
    if not re.fullmatch(r"\d{4}-\d{2}-\d{2}", str(e.get("date", ""))):
        bad.append("date format")
    if e.get("kind") not in list(KINDS):
        bad.append("kind")
    paths = e.get("paths")
    if not isinstance(paths, list) or not paths or \
            not all(isinstance(p, str) and ITEM_RE.match(p) for p in paths):
        bad.append("paths")
    if "expires_after" in e and not re.fullmatch(r"\d{4}-\d{2}-\d{2}", str(e.get("expires_date", ""))):
        bad.append("expires_after needs expires_date")
    return bad


def main():
    parser = argparse.ArgumentParser(prog="sign-loosening.sh")
    parser.add_argument("id", nargs="?")
    parser.add_argument("--all", action="store_true")
    parser.add_argument("--key", default=os.path.expanduser("~/.ssh/id_ed25519"))
    parser.add_argument("--root", default=sys.argv[1])
    args = parser.parse_args(sys.argv[2:])
    if bool(args.id) == bool(args.all):
        parser.error("give exactly one of <id> or --all")
    if not os.path.exists(args.key):
        parser.error("--key %s does not exist" % args.key)

    ledger = os.path.join(os.path.realpath(args.root), LEDGER_REL)
    if os.path.islink(ledger) or not os.path.isfile(ledger):
        print("sign-loosening: %s is not a regular file" % ledger, file=sys.stderr)
        return 1
    with open(ledger, encoding="utf-8") as fh:
        raw = fh.read()
    try:
        doc = json.loads(raw)
    except ValueError as exc:
        print("sign-loosening: %s is not JSON: %s" % (LEDGER_REL, exc), file=sys.stderr)
        return 1
    if not isinstance(doc, dict) or doc.get("schema") != 1 or doc.get("namespace") != NAMESPACE \
            or not isinstance(doc.get("entries"), list):
        print("sign-loosening: ledger header must be schema 1, namespace %s" % NAMESPACE, file=sys.stderr)
        return 1
    ids = [e.get("id") for e in doc["entries"] if isinstance(e, dict)]
    if len(ids) != len(set(ids)):
        print("sign-loosening: duplicate entry ids", file=sys.stderr)
        return 1

    if args.all:
        targets = [e for e in doc["entries"] if isinstance(e, dict) and not e.get("signature")]
        if not targets:
            print("sign-loosening: no unsigned entries")
            return 0
    else:
        targets = [e for e in doc["entries"] if isinstance(e, dict) and e.get("id") == args.id]
        if not targets:
            print("sign-loosening: no entry %s" % args.id, file=sys.stderr)
            return 1
        if targets[0].get("signature"):
            print("sign-loosening: %s is already signed; if it was changed on purpose, review the "
                  "change and delete its \"signature\" field by hand first" % args.id, file=sys.stderr)
            return 1
    for e in targets:
        bad = problems(e)
        if bad:
            print("sign-loosening: refusing malformed %s: %s" % (e.get("id"), ", ".join(bad)), file=sys.stderr)
            return 1

    with tempfile.TemporaryDirectory(prefix="sign-loosening-") as tmp:
        files = []
        for e in targets:
            data = canonical(e)
            print("=== %s (%s, kind %s): %s" % (e["id"], e["checkpoint"], e["kind"], e["what"]))
            sys.stdout.write(data.decode("ascii"))
            path = os.path.join(tmp, e["id"])
            with open(path, "wb") as fh:
                fh.write(data)
            files.append(path)
        sys.stdout.flush()
        # This program arrives on stdin (the heredoc below), so give
        # ssh-keygen the terminal for a passphrase prompt; without one it
        # falls back to ssh-askpass, which may not be installed.
        try:
            tty = open("/dev/tty", "rb")
        except OSError:
            tty = None
        try:
            proc = subprocess.run(["ssh-keygen", "-q", "-Y", "sign", "-f", args.key, "-n", NAMESPACE] + files,
                                  stdin=tty if tty is not None else subprocess.DEVNULL)
        finally:
            if tty is not None:
                tty.close()
        if proc.returncode != 0:
            print("sign-loosening: ssh-keygen failed (exit %d); ledger unchanged" % proc.returncode,
                  file=sys.stderr)
            return 1
        signers = os.path.join(os.path.realpath(args.root), SIGNERS_REL)
        for e, path in zip(targets, files):
            with open(path + ".sig", encoding="ascii") as fh:
                e["signature"] = fh.read()
            # Check the new signature the way strictness-check will.
            with open(path, "rb") as stdin:
                ok = os.path.isfile(signers) and subprocess.run(
                    ["ssh-keygen", "-Y", "verify", "-f", signers, "-I", PRINCIPAL,
                     "-n", NAMESPACE, "-s", path + ".sig"], stdin=stdin,
                    stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL).returncode == 0
            if not ok:
                print("sign-loosening: the signature of %s does not verify against %s "
                      "(principal %s): wrong key?; ledger unchanged" % (e["id"], SIGNERS_REL, PRINCIPAL),
                      file=sys.stderr)
                return 1

    # Re-read and compare: refuse if the ledger changed while signing.
    with open(ledger, encoding="utf-8") as fh:
        if fh.read() != raw:
            print("sign-loosening: ledger changed while signing; nothing written", file=sys.stderr)
            return 1
    out = json.dumps(doc, indent=2, ensure_ascii=True) + "\n"
    d = os.path.dirname(ledger)
    fd, tmp_path = tempfile.mkstemp(prefix=".loosening-ledger.", dir=d)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            fh.write(out)
            fh.flush()
            os.fsync(fh.fileno())
        os.chmod(tmp_path, 0o644)
        os.replace(tmp_path, ledger)
    except BaseException:
        if os.path.exists(tmp_path):
            os.unlink(tmp_path)
        raise
    print("sign-loosening: signed %s" % ", ".join(e["id"] for e in targets))
    return 0


sys.exit(main())
PY
