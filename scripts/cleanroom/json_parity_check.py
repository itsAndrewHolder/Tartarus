#!/usr/bin/env python3
"""json_parity_check.py - stdlib-only JSON parity harness.

Usage:
    python3 -I json_parity_check.py gen SPEC_MD WORKDIR
    python3 -I json_parity_check.py check WORKDIR

Deterministic: a single random.Random(4004) is consumed in fixed order.
No recursion is used anywhere (all tree walks are iterative).
"""

import json
import os
import random
import re
import sys

HEXD = set("0123456789ABCDEF")


# --------------------------------------------------------------------------
# spec decoding
# --------------------------------------------------------------------------
def decode_spec(s):
    """Left-to-right scan: `<hh>` (two uppercase hex digits) is one byte,
    every other character contributes its UTF-8 bytes."""
    out = bytearray()
    i = 0
    n = len(s)
    while i < n:
        ch = s[i]
        if (ch == "<" and i + 3 < n and s[i + 1] in HEXD
                and s[i + 2] in HEXD and s[i + 3] == ">"):
            out.append(int(s[i + 1:i + 3], 16))
            i += 4
        else:
            out.extend(ch.encode("utf-8"))
            i += 1
    return bytes(out)


# --------------------------------------------------------------------------
# shared byte vocabularies for mutants
# --------------------------------------------------------------------------
SINGLE = (b'{}[]:,"\\ \t\n\r0123456789-+.eEtrufalsnx'
          + bytes([0, 1, 0x0B, 0x1F, 0x7F, 0x80, 0xFF]))

FRAGMENTS = [
    b"\\u",
    b"D800",
    b"DC00",
    b"00e9",
    "\u00e9".encode("utf-8"),
    "\u20ac".encode("utf-8"),
    "\U0001f600".encode("utf-8"),
    b"\xed\xa0\x80",
    b"\xc0\x80",
    b"\xf4\x90\x80\x80",
    b"\xef\xbb\xbf",
    b"true",
    b"null",
    b'"a":',
    b"[",
    b"{",
]

PLAIN = ("abcdefghijklmnopqrstuvwxyz"
         "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789 ")
PLAIN_LEN = len(PLAIN)

# Escapes emitted literally into the JSON text (é via ensure_ascii=True).
ESCAPES = ["\\n", '\\"', "\\\\", "\\t", "\\u00e9"]

VALID_UTF8 = [
    b"\xc3\xa9",
    b"\xc2\xa0",
    b"\xe2\x82\xac",
    b"\xe2\x9c\x93",
    b"\xf0\x9f\x98\x80",
]
ILLFORMED = [b"\x80", b"\xc3", b"\xed\xa0\x80", b"\xc0\xaf", b"\xf5"]


# --------------------------------------------------------------------------
# framing helpers
# --------------------------------------------------------------------------
def write_frames(path, frames):
    with open(path, "wb") as f:
        for fr in frames:
            f.write(len(fr).to_bytes(4, "little"))
            f.write(fr)


def read_frames(path):
    with open(path, "rb") as f:
        data = f.read()
    frames = []
    i = 0
    n = len(data)
    while i + 4 <= n:
        ln = int.from_bytes(data[i:i + 4], "little")
        i += 4
        frames.append(data[i:i + ln])
        i += ln
    return frames


# --------------------------------------------------------------------------
# oracle
# --------------------------------------------------------------------------
def _bad_constant(_x):
    raise ValueError("non-standard JSON constant")


def oracle_accepts(b):
    try:
        text = b.decode("utf-8")
    except UnicodeDecodeError:
        return False
    if text.startswith("\ufeff"):
        return False
    try:
        val = json.loads(text, parse_constant=_bad_constant)
    except (ValueError, RecursionError):
        return False

    # iterative depth / string-encoding walk
    stack = [(val, 0)]
    while stack:
        v, parent_depth = stack.pop()
        if isinstance(v, (list, dict)):
            d = parent_depth + 1
            if d > 64:
                return False
            if isinstance(v, list):
                for item in v:
                    stack.append((item, d))
            else:
                for k, item in v.items():
                    stack.append((k, d))
                    stack.append((item, d))
        elif isinstance(v, str):
            try:
                v.encode("utf-8")
            except UnicodeEncodeError:
                return False
    return True


# --------------------------------------------------------------------------
# mutation
# --------------------------------------------------------------------------
def mutate_one(rng, data):
    """Apply a single random op to bytearray `data` in place."""
    op = rng.randrange(6)
    L = len(data)
    if op == 0:  # insert single byte
        pos = rng.randrange(L + 1)
        data[pos:pos] = bytes([SINGLE[rng.randrange(len(SINGLE))]])
    elif op == 1:  # insert fragment
        pos = rng.randrange(L + 1)
        data[pos:pos] = FRAGMENTS[rng.randrange(len(FRAGMENTS))]
    elif op == 2:  # delete one byte
        if L > 0:
            pos = rng.randrange(L)
            del data[pos]
    elif op == 3:  # replace one byte
        if L > 0:
            pos = rng.randrange(L)
            data[pos] = SINGLE[rng.randrange(len(SINGLE))]
    elif op == 4:  # duplicate a random slice
        if L > 0:
            a = rng.randrange(L)
            b = rng.randrange(L + 1)
            if a > b:
                a, b = b, a
            pos = rng.randrange(L + 1)
            data[pos:pos] = data[a:b]
    else:  # truncate
        pos = rng.randrange(L + 1)
        del data[pos:]


def gen_mutants(rng, accepted, count):
    mutants = []
    for _ in range(count):
        seed = accepted[rng.randrange(len(accepted))]
        data = bytearray(seed)
        nops = rng.randint(1, 3)
        for _ in range(nops):
            mutate_one(rng, data)
        mutants.append(bytes(data))
    return mutants


# --------------------------------------------------------------------------
# nesting frames
# --------------------------------------------------------------------------
def gen_nest():
    frames = []  # (bytes, depth)
    for d in range(1, 81):
        # 1: pure array nesting
        frames.append((("[" * d + "]" * d).encode("utf-8"), d))
        # 2: object chain
        frames.append((('{"a":' * (d - 1) + "{}" + "}" * (d - 1)).encode("utf-8"), d))
        # 3: alternating
        parts = []
        for i in range(0, d - 1):
            parts.append("[" if i % 2 == 0 else '{"a":')
        parts.append("{}")
        for i in range(d - 2, -1, -1):
            parts.append("]" if i % 2 == 0 else "}")
        frames.append(("".join(parts).encode("utf-8"), d))
    return frames


# --------------------------------------------------------------------------
# profile generators (each returns bytes)
# --------------------------------------------------------------------------
def _profile_bounds(target):
    return int(target * 0.95), int(target * 1.05)


def make_small(rng, lo, hi):
    parts = []
    total = 2
    while total < lo:
        obj = {
            "id": rng.randrange(1 << 31),
            "name": rng.choice(["alpha", "beta", "gamma"]) + "-" + str(rng.randrange(1000)),
            "ok": True,
            "tag": "x" + str(rng.randrange(100000)),
            "n": None,
            "f": False,
        }
        s = json.dumps(obj, separators=(",", ":"))
        parts.append(s)
        total += len(s) + 1
    return ("[" + ",".join(parts) + "]").encode("utf-8")


def make_string_body(rng, target_len):
    parts = []
    total = 0
    while total < target_len:
        run = rng.randint(40, 70)
        run = min(run, target_len - total)
        chars = [PLAIN[rng.randrange(PLAIN_LEN)] for _ in range(run)]
        parts.append("".join(chars))
        total += run
        if total < target_len:
            e = ESCAPES[rng.randrange(len(ESCAPES))]
            parts.append(e)
            total += len(e)
    return "".join(parts)


def make_strings(rng, lo, hi):
    elems = []
    total = 2
    while total < lo:
        L = rng.randint(1024, 4096)
        body = make_string_body(rng, L)
        el = '"' + body + '"'
        elems.append(el)
        total += len(el) + 1
    return ("[" + ",".join(elems) + "]").encode("utf-8")


def _num_token(rng):
    r = rng.randrange(4)
    if r == 0:
        return str(rng.randrange(-(10 ** 9), 10 ** 9))
    if r == 1:
        return "-" + str(rng.randrange(0, 10 ** 6))
    if r == 2:
        sign = "-" if rng.random() < 0.5 else ""
        ip = rng.randrange(0, 10 ** 4)
        fp = rng.randrange(0, 1000)
        return "%s%d.%03d" % (sign, ip, fp)
    m = rng.randrange(1, 10)
    frac = rng.randrange(0, 100)
    e = rng.randrange(-30, 31)
    if rng.random() < 0.5:
        return "%d.%02de%d" % (m, frac, e)
    return "%d.%02dE%d" % (m, frac, e)


def make_numbers(rng, lo, hi):
    toks = []
    total = 2
    while total < lo:
        t = _num_token(rng)
        toks.append(t)
        total += len(t) + 1
    return ("[" + ",".join(toks) + "]").encode("utf-8")


def _deep_block():
    parts = []
    for i in range(60):
        parts.append('{"k":' if i % 2 == 0 else "[")
    parts.append("1")
    for i in range(59, -1, -1):
        parts.append("}" if i % 2 == 0 else "]")
    return "".join(parts)


def make_deep(rng, lo, hi):
    block = _deep_block()
    blocks = []
    total = 2
    while total < lo:
        blocks.append(block)
        total += len(block) + 1
    return ("[" + ",".join(blocks) + "]").encode("utf-8")


def make_mixed(rng, lo, hi, step):
    files = []
    gates = []
    notes = []
    obj = {"schema_version": 2, "files": files, "gates": gates, "notes": notes}

    def file_item():
        return {
            "path": "core/x/f%d.c" % rng.randrange(10000),
            "sha256": "%064x" % rng.getrandbits(256),
            "size": rng.randrange(0, 1 << 20),
        }

    def gate_item():
        diags = []
        for _ in range(rng.randint(1, 3)):
            diags.append({
                "rule": "T-%d" % rng.randrange(100),
                "line": rng.randrange(1, 5000),
                "message": "text with \u00e9 \u20ac \U0001f600",
            })
        return {
            "name": "L1-gcc",
            "status": "pass",
            "duration_ms": rng.randrange(0, 5000),
            "diagnostics": diags,
        }

    def note_item():
        base = "UTF-8 text caf\u00e9 \u20ac \U0001f600 "
        extra = "".join(PLAIN[rng.randrange(PLAIN_LEN)] for _ in range(rng.randint(10, 80)))
        return base + extra

    idx = 0
    it = 0
    while True:
        k = idx % 3
        if k == 0:
            files.append(file_item())
        elif k == 1:
            gates.append(gate_item())
        else:
            notes.append(note_item())
        idx += 1
        it += 1
        if it % step == 0:
            data = json.dumps(obj, ensure_ascii=False, separators=(",", ":")).encode("utf-8")
            L = len(data)
            if L >= lo:
                return data


# --------------------------------------------------------------------------
# escape helpers
# --------------------------------------------------------------------------
PIECES = ([bytes([c]) for c in range(0x20, 0x7F)]
          + [bytes([c]) for c in range(0x00, 0x20)]
          + [b'"', b"\\"]
          + VALID_UTF8)


def rand_escape_string(rng):
    target = rng.randint(0, 40)
    out = bytearray()
    while len(out) < target:
        if rng.random() < 0.1:
            p = ILLFORMED[rng.randrange(len(ILLFORMED))]
        else:
            p = PIECES[rng.randrange(len(PIECES))]
        out.extend(p)
    return bytes(out[:target])


# --------------------------------------------------------------------------
# gen
# --------------------------------------------------------------------------
def gen(spec_path, workdir):
    os.makedirs(workdir, exist_ok=True)
    rng = random.Random(4004)

    # 1. seeds -------------------------------------------------------------
    with open(spec_path, "r", encoding="utf-8") as f:
        lines = f.read().splitlines()
    pat_a = re.compile(r"^\| (A\d\d) \| `(.*?)` \|")
    pat_r = re.compile(r"^\| (R\d+) \| `(.*?)` \|")
    seeds = []
    for line in lines:
        m = pat_a.match(line) or pat_r.match(line)
        if m:
            seeds.append((m.group(1), decode_spec(m.group(2))))
    assert len(seeds) == 158, "expected 158 seeds, got %d" % len(seeds)
    accepted = [b for code, b in seeds if code.startswith("A")]

    corpus_frames = []
    corpus_meta = []
    for _code, b in seeds:
        corpus_frames.append(b)
        corpus_meta.append({"kind": "seed", "depth": None})

    # 2. mutants -----------------------------------------------------------
    mutants = gen_mutants(rng, accepted, 50000)
    for m in mutants:
        corpus_frames.append(m)
        corpus_meta.append({"kind": "mutant", "depth": None})

    # 3. nest --------------------------------------------------------------
    for b, d in gen_nest():
        corpus_frames.append(b)
        corpus_meta.append({"kind": "nest", "depth": d})

    # 4. profiles ----------------------------------------------------------
    target = 1048576
    lo, hi = _profile_bounds(target)
    profile_specs = [
        ("small", lambda r: make_small(r, lo, hi)),
        ("strings", lambda r: make_strings(r, lo, hi)),
        ("numbers", lambda r: make_numbers(r, lo, hi)),
        ("deep", lambda r: make_deep(r, lo, hi)),
        ("mixed", lambda r: make_mixed(r, lo, hi, 20)),
    ]
    for name, maker in profile_specs:
        data = maker(rng)
        assert oracle_accepts(data), "profile %s failed oracle" % name
        with open(os.path.join(workdir, "prof_%s.json" % name), "wb") as f:
            f.write(data)
        sys.stderr.write("%s %d\n" % (name, len(data)))
        corpus_frames.append(data)
        corpus_meta.append({"kind": "profile", "depth": None})

    # 5. corpus ------------------------------------------------------------
    write_frames(os.path.join(workdir, "corpus.bin"), corpus_frames)
    with open(os.path.join(workdir, "corpus_meta.json"), "w", encoding="utf-8") as f:
        json.dump(corpus_meta, f)

    # 6. mixed4k -----------------------------------------------------------
    lo4, hi4 = 3840, 4352
    mixed4k = make_mixed(rng, lo4, hi4, 1)
    assert lo4 <= len(mixed4k) <= hi4, "mixed4k size %d" % len(mixed4k)
    assert oracle_accepts(mixed4k)
    with open(os.path.join(workdir, "mixed4k.json"), "wb") as f:
        f.write(mixed4k)

    # 7. escape ------------------------------------------------------------
    esc_frames = []
    esc_meta = []
    for i in range(256):
        esc_frames.append(bytes([i]))
        esc_meta.append("single")
    for b0 in range(256):
        for b1 in range(256):
            esc_frames.append(bytes([b0, b1]))
            esc_meta.append("pair")
    for _ in range(20000):
        esc_frames.append(rand_escape_string(rng))
        esc_meta.append("random")
    write_frames(os.path.join(workdir, "escape.bin"), esc_frames)
    with open(os.path.join(workdir, "escape_meta.json"), "w", encoding="utf-8") as f:
        json.dump(esc_meta, f)

    return 0


# --------------------------------------------------------------------------
# check
# --------------------------------------------------------------------------
def check(workdir):
    cat_fail = {}

    def fail(cat, d):
        lst = cat_fail.setdefault(cat, [])
        if len(lst) < 10:
            lst.append(d)

    # ---- corpus ----------------------------------------------------------
    corpus_ok = True
    accepted_n = 0
    both_compared = 0
    kinds = {}
    up_inv = 0
    up_ref = 0
    up_inv_wrong = 0
    up_ref_wrong = 0

    try:
        frames = read_frames(os.path.join(workdir, "corpus.bin"))
        with open(os.path.join(workdir, "corpus_meta.json"), "r", encoding="utf-8") as f:
            meta = json.load(f)
        with open(os.path.join(workdir, "parse.txt"), "r", encoding="utf-8") as f:
            raw_lines = f.read().splitlines()
    except (OSError, ValueError) as e:
        fail("corpus:io", {"error": str(e)})
        frames = []
        meta = []
        raw_lines = []

    rows = []
    for line in raw_lines:
        line = line.strip()
        if not line:
            continue
        p = line.split()
        if len(p) < 9:
            fail("corpus:row", {"line": line})
            corpus_ok = False
            continue
        try:
            rows.append((int(p[0]), int(p[1]), int(p[2]), p[3],
                         int(p[4]), int(p[5]), int(p[6]), int(p[7]), p[8]))
        except ValueError:
            fail("corpus:row", {"line": line})
            corpus_ok = False

    if len(rows) != len(frames):
        fail("corpus:count", {"rows": len(rows), "frames": len(frames)})
        corpus_ok = False

    limit = min(len(rows), len(frames))
    for i in range(limit):
        (idx, a_st, a_cnt, a_hash, c_st, c_cnt, b_st, b_cnt, b_hash) = rows[i]
        frame = frames[i]
        m = meta[i] if i < len(meta) else {"kind": "unknown", "depth": None}
        kind = m.get("kind")
        depth = m.get("depth")
        kinds[kind] = kinds.get(kind, 0) + 1

        oracle = oracle_accepts(frame)

        # (a) our accept status matches oracle
        if (a_st == 0) != oracle:
            fail("corpus:status", {"i": i, "kind": kind, "a_st": a_st, "oracle": oracle})
            corpus_ok = False

        # (b) canonical stage agrees with ours
        if not (c_st == a_st and (a_st != 0 or c_cnt == a_cnt)):
            fail("corpus:canon", {"i": i, "a_st": a_st, "a_cnt": a_cnt,
                                   "c_st": c_st, "c_cnt": c_cnt})
            corpus_ok = False

        # (c) deep nest must be DEPTH (4)
        if kind == "nest" and depth is not None and depth > 64:
            if a_st != 4:
                fail("corpus:depth", {"i": i, "depth": depth, "a_st": a_st})
                corpus_ok = False

        # (d) token parity when both accept
        if a_st == 0 and b_st == 0:
            both_compared += 1
            if not (a_cnt == b_cnt and a_hash == b_hash):
                fail("corpus:tokens", {"i": i, "a_cnt": a_cnt, "b_cnt": b_cnt,
                                        "a_hash": a_hash, "b_hash": b_hash})
                corpus_ok = False

        # (e) profiles must be accepted by both
        if kind == "profile":
            if not (a_st == 0 and b_st == 0):
                fail("corpus:profile", {"i": i, "a_st": a_st, "b_st": b_st})
                corpus_ok = False

        # counters
        if a_st == 0:
            accepted_n += 1
        # Upstream gaps: ours must refuse what the upstream wrongly accepts,
        # and accept what the upstream wrongly refuses.
        if b_st == 0 and not oracle:
            up_inv += 1
            if a_st == 0:
                up_inv_wrong += 1
        if oracle and b_st != 0:
            up_ref += 1
            if a_st != 0:
                up_ref_wrong += 1

    upstream_ok = (up_inv > 0 and up_ref > 0
                   and up_inv_wrong == 0 and up_ref_wrong == 0)

    # ---- escape ----------------------------------------------------------
    escape_ok = True
    ok_frames = 0
    inval_frames = 0
    try:
        eframes = read_frames(os.path.join(workdir, "escape.bin"))
        with open(os.path.join(workdir, "escape.txt"), "r", encoding="utf-8") as f:
            elines = f.read().splitlines()
    except (OSError, ValueError) as e:
        fail("escape:io", {"error": str(e)})
        eframes = []
        elines = []

    erows = []
    for line in elines:
        line = line.strip()
        if not line:
            continue
        p = line.split()
        if len(p) < 5:
            fail("escape:row", {"line": line})
            escape_ok = False
            continue
        erows.append(p)

    if len(erows) != len(eframes):
        fail("escape:count", {"rows": len(erows), "frames": len(eframes)})
        escape_ok = False

    elimit = min(len(erows), len(eframes))
    for i in range(elimit):
        p = erows[i]
        frame = eframes[i]
        try:
            idx = int(p[0])
            st = int(p[1])
            R = int(p[2])
            hexout = p[3]
            rt = p[4]
        except ValueError:
            fail("escape:parse", {"i": i, "line": " ".join(p)})
            escape_ok = False
            continue

        try:
            text = frame.decode("utf-8")
            valid = True
        except UnicodeDecodeError:
            valid = False

        if valid:
            exp = json.dumps(text, ensure_ascii=False)[1:-1].encode("utf-8")
            want_hex = exp.hex() if exp else "-"
            if not (st == 0 and R == len(exp) and hexout == want_hex and rt == "1"):
                fail("escape:frame", {"i": i, "st": st, "R": R,
                                      "need_R": len(exp), "hexout": hexout,
                                      "need_hex": want_hex, "rt": rt})
                escape_ok = False
            else:
                ok_frames += 1
        else:
            if st != 3:
                fail("escape:frame", {"i": i, "st": st, "need": 3})
                escape_ok = False
            else:
                inval_frames += 1

    # ---- resume ----------------------------------------------------------
    resume_ok = True
    try:
        with open(os.path.join(workdir, "resume.json"), "r", encoding="utf-8") as f:
            resume_obj = json.load(f)
    except (OSError, ValueError) as e:
        fail("resume:io", {"error": str(e)})
        resume_obj = None
        resume_ok = False

    if resume_obj is not None:
        stack = [resume_obj]
        while stack:
            v = stack.pop()
            if isinstance(v, bool):
                if v is not True:
                    fail("resume:value", {"value": v})
                    resume_ok = False
            elif isinstance(v, dict):
                for kk, vv in v.items():
                    stack.append(kk)
                    stack.append(vv)
            elif isinstance(v, list):
                for item in v:
                    stack.append(item)

    # ---- summary ---------------------------------------------------------
    parity_passed = bool(corpus_ok and escape_ok and resume_ok)

    def group(prefix):
        out = {}
        for k, v in cat_fail.items():
            if k.startswith(prefix + ":"):
                out[k.split(":", 1)[1]] = v
        return out

    summary = {
        "corpus": {
            "ok": corpus_ok,
            "frames": len(frames),
            "rows": len(rows),
            "accepted": accepted_n,
            "both_compared": both_compared,
            "kinds": kinds,
            "upstream_accepts_invalid": up_inv,
            "upstream_refuses_valid": up_ref,
            "ours_wrong_on_upstream_gaps": up_inv_wrong + up_ref_wrong,
            "failures": group("corpus"),
        },
        "escape": {
            "ok": escape_ok,
            "frames": len(eframes),
            "ok_frames": ok_frames,
            "inval_frames": inval_frames,
            "failures": group("escape"),
        },
        "resume": {
            "ok": resume_ok,
            "data": resume_obj,
            "failures": group("resume"),
        },
        "parity_passed": parity_passed,
        "upstream_failing_cases_passed": bool(upstream_ok),
    }

    print(json.dumps(summary, indent=2))
    return 0 if (parity_passed and upstream_ok) else 1


# --------------------------------------------------------------------------
# entry point
# --------------------------------------------------------------------------
def main(argv):
    if len(argv) >= 4 and argv[1] == "gen":
        return gen(argv[2], argv[3])
    if len(argv) >= 3 and argv[1] == "check":
        return check(argv[2])
    sys.stderr.write("usage: %s gen SPEC_MD WORKDIR | check WORKDIR\n" % argv[0])
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv))
