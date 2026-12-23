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
#   --key   the private key to sign with (a key held by ssh-agent works too:
#           pass its .pub file). Without it (CP 8.21h) the script looks under
#           ~/.ssh (subfolders too) for the one *.pub whose key equals the
#           "andrew" line of docs/allowed_signers and signs with the private
#           file next to it; none or several such keys stop it with the paths
#           to choose from (never the key itself).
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
import fnmatch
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
KINDS = "abcdefghijkl"
FIELDS = {"id", "date", "checkpoint", "what", "kind", "paths", "reason",
          "expires_after", "expires_date", "signature", "causes"}
ITEM_RE = re.compile(r"^(\S+?):(\d+) (.+)$")


def key_blob(line):
    """(options, ("<type>", "<base64>")) of an OpenSSH public key line (options
    are the allowed_signers fields before the key type), or None."""
    fields = line.split()
    for i, tok in enumerate(fields):
        if (tok.startswith("ssh-") or tok.startswith("ecdsa-") or tok.startswith("sk-")) \
                and i + 1 < len(fields):
            return fields[:i], (tok, fields[i + 1])
    return None


def signs_for_us(options):
    """False for an allowed_signers key that cannot sign a ledger entry: a
    certificate authority, or a namespaces= list without ours."""
    for opt in options:
        low = opt.lower()
        if low == "cert-authority":
            return False
        if low.startswith("namespaces="):
            spaces = [x.strip() for x in opt.split("=", 1)[1].strip('"').split(",")]
            if not any(fnmatch.fnmatchcase(NAMESPACE, x) for x in spaces):
                return False
    return True


def find_key(signers):
    """(private key path, None) for the one ~/.ssh key listed for PRINCIPAL in
    the signers file, else (None, message). Reads only public halves."""
    try:
        with open(signers, encoding="utf-8") as fh:
            lines = fh.read().splitlines()
    except OSError as exc:
        return None, "cannot read %s (%s); pass --key <private key>" % (SIGNERS_REL, exc)
    wanted = set()
    for line in lines:
        fields = line.split()
        if not fields or line.lstrip().startswith("#"):
            continue
        # Principals are a comma list of names or patterns, as -Y verify -I reads them.
        if not any(fnmatch.fnmatchcase(PRINCIPAL, x) for x in fields[0].split(",")):
            continue
        parsed = key_blob(" ".join(fields[1:]))
        if parsed and signs_for_us(parsed[0]):
            wanted.add(parsed[1])
    if not wanted:
        return None, "%s lists no signing key for %s; pass --key <private key>" % (SIGNERS_REL, PRINCIPAL)
    ssh_dir = os.path.join(os.path.expanduser("~"), ".ssh")
    matches, orphans, unread = [], [], []
    for dirpath, dirnames, filenames in os.walk(ssh_dir):
        dirnames.sort()
        for name in sorted(filenames):
            if not name.endswith(".pub"):
                continue
            pub = os.path.join(dirpath, name)
            try:
                with open(pub, encoding="utf-8", errors="replace") as fh:
                    parsed = key_blob(fh.readline())
            except OSError:
                unread.append(pub)
                continue
            if not parsed or parsed[1] not in wanted:
                continue
            # Beside the file, or beside its target when the .pub is a link.
            private = None
            for cand in (pub[:-len(".pub")], os.path.realpath(pub)[:-len(".pub")]):
                if os.path.isfile(cand):
                    private = cand
                    break
            if private is None:
                orphans.append(pub)
            elif private not in matches:
                matches.append(private)
    if len(matches) == 1:
        return matches[0], None
    if not matches:
        msg = "no key under %s matches the %s line of %s" % (ssh_dir, PRINCIPAL, SIGNERS_REL)
        if orphans:
            msg += " with a private file beside it (public half only: %s; for an ssh-agent key " \
                   "pass its .pub)" % ", ".join(orphans)
        if unread:
            msg += " (could not read: %s)" % ", ".join(unread)
        return None, msg + "; pass --key <private key>"
    return None, "several keys under %s match the %s line of %s: %s; pass --key with one of them" % (
        ssh_dir, PRINCIPAL, SIGNERS_REL, ", ".join(matches))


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
    # CP 9.13g: why each row grew that a new compiler made more than 5% larger.
    if "causes" in e and (e.get("kind") != "l" or not isinstance(e["causes"], dict) or not all(
            isinstance(v, str) and v.strip() for v in e["causes"].values())):
        bad.append("causes")
    return bad


def main():
    parser = argparse.ArgumentParser(prog="sign-loosening.sh")
    parser.add_argument("id", nargs="?")
    parser.add_argument("--all", action="store_true")
    parser.add_argument("--key")
    parser.add_argument("--root", default=sys.argv[1])
    args = parser.parse_args(sys.argv[2:])
    if bool(args.id) == bool(args.all):
        parser.error("give exactly one of <id> or --all")
    if args.key is not None and not os.path.exists(args.key):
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

    if args.key is None:
        args.key, why = find_key(os.path.join(os.path.realpath(args.root), SIGNERS_REL))
        if args.key is None:
            print("sign-loosening: %s; ledger unchanged" % why, file=sys.stderr)
            return 1
        print("sign-loosening: signing with %s (its .pub matches %s)" % (args.key, SIGNERS_REL))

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
