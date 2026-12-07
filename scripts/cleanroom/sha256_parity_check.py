#!/usr/bin/env python3
"""Compare the parity driver's two digest columns with Python hashlib.

Reads the driver output on stdin, prints a JSON summary, exits 1 on any
mismatch of the tartarus column. The upstream column is reported, not gated.
"""
import hashlib
import json
import sys

M56 = b"abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq"
M112 = (b"abcdefghbcdefghicdefghijdefghijkefghijklfghijklmghijklmn"
        b"hijklmnoijklmnopjklmnopqklmnopqrlmnopqrsmnopqrstnopqrstu")
SPEC_CHECKSUM = "2596dc78bf91fcc2d7cdba569d85e7c20f5d24bdc74fb082da12c7272515aa28"


def pattern(n):
    return bytes((31 * i + 7) % 256 for i in range(n))


def expected(name):
    if name == "std:empty":
        return hashlib.sha256(b"").hexdigest()
    if name == "std:abc":
        return hashlib.sha256(b"abc").hexdigest()
    if name == "std:56":
        return hashlib.sha256(M56).hexdigest()
    if name == "std:112":
        return hashlib.sha256(M112).hexdigest()
    if name in ("std:million_a", "extra:million_a_step9"):
        return hashlib.sha256(b"a" * 1000000).hexdigest()
    if name.startswith("P:"):
        return hashlib.sha256(pattern(int(name[2:]))).hexdigest()
    if name == "extra:P_1MiB":
        return hashlib.sha256(pattern(1048576)).hexdigest()
    if name == "extra:family_checksum":
        fam = b"".join(hashlib.sha256(pattern(n)).digest() for n in range(201))
        got = hashlib.sha256(fam).hexdigest()
        assert got == SPEC_CHECKSUM, "spec checksum disagrees with hashlib"
        return got
    raise ValueError(name)


def main():
    spec = {"tartarus": 0, "upstream": 0}
    extra = {"tartarus": 0, "upstream": 0}
    fails = {"tartarus": [], "upstream": []}
    caps = {}
    for line in sys.stdin:
        parts = line.split()
        if not parts:
            continue
        if parts[0].startswith("capability:"):
            caps[parts[0].split(":", 1)[1]] = {"tartarus": parts[1] == "1",
                                               "upstream": parts[2] == "1"}
            continue
        name, da, db = parts
        want = expected(name)
        bucket = extra if name.startswith("extra:") else spec
        for impl, got in (("tartarus", da), ("upstream", db)):
            if got == want:
                bucket[impl] += 1
            else:
                fails[impl].append(name)
    out = {"spec_vectors_matched": spec, "extra_vectors_matched": extra,
           "mismatches": fails, "capabilities": caps,
           "parity_passed": spec["tartarus"] == 206 and spec["upstream"] == 206
           and not fails["tartarus"] and not fails["upstream"]}
    print(json.dumps(out, indent=2))
    return 0 if spec["tartarus"] == 206 and not fails["tartarus"] else 1


if __name__ == "__main__":
    sys.exit(main())
