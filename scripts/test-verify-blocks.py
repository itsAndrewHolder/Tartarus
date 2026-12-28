#!/usr/bin/env python3
"""scripts/test-verify-blocks.py (CP 9.19a): random Verify blocks whose meaning
is known, against scripts/card-verify.sh.

  test-verify-blocks.py [<seed> [<blocks>]]

Each block is a random tree of commands that pass or fail, in lists (&&, ||, !, |),
groups, loops, ifs and cases. meaning() goes through the tree and says whether a command
of the block failed and nothing acted on it. Such a block has to be refused before
it runs, or to fail when it runs; one that passes is a hole. scripts/test-card-verify.sh
runs it with one fixed seed. After a change of blind_spot() or unseen_command() run
it with a few others and some thousand blocks.

Exit codes: 0 no hole, 1 a hole (printed), 2 usage."""

import os
import random
import subprocess
import sys
from pathlib import Path

sys.dont_write_bytecode = True
HERE = os.path.dirname(os.path.abspath(__file__))
PASSES = ("test -d .", "test -d .", "true", "echo x", "n=1", "( exit 0 )", "[[ -d . ]]", "x=$(echo hi)")
FAILS = ("test -d nothing", "false", "( exit 3 )", "[[ -d nothing ]]", "x=$(false)", "((0))")
LEAVES = "exit 1"
# What the runner does around a block (build_prologue and end_line in card-verify.sh).
PROLOGUE = ("set -Eeuo pipefail\nshopt -s inherit_errexit\n"
            "_cv_was() { if [ \"$1\" -ne 0 ]; then exit \"$1\"; fi; }\n")


class Left(Exception):
    pass


def runner():
    """The functions of the Python program in card-verify.sh."""
    with open(os.path.join(HERE, "card-verify.sh"), encoding="utf-8") as f:
        text = f.read()
    body = text[text.index("<<'PY'\n") + 6:text.rindex("\nPY")]
    call = "sys.exit(main(sys.argv))"
    if body.count(call) != 1:
        sys.exit("test-verify-blocks: card-verify.sh does not end as expected")
    sys.path.insert(0, HERE)
    sys.argv = ["-", os.path.dirname(HERE), "0.0"]
    names = {"__name__": "card_verify"}
    exec(compile(body.replace(call, "pass"), "card-verify.sh", "exec"), names)
    names["closelib"].left_out = lambda root: []
    return names


class Block:
    def __init__(self, rnd):
        self.rnd = rnd
        self.unseen = False
        self.tree = self.some(2, (1, 2, 2, 3))

    def some(self, depth, sizes=(1, 1, 2, 2, 3)):
        return [self.list_(depth) for _ in range(self.rnd.choice(sizes))]

    def command(self, depth):
        if depth <= 0 or self.rnd.random() < .62:
            return self.rnd.choice(("pass", "pass", "fail"))
        kind = self.rnd.choice(("{", "{", "(", "(", "if", "if", "for", "for", "case"))
        if kind == "if":
            return kind, self.list_(depth - 1), self.some(depth - 1), self.some(depth - 1) if self.rnd.random() < .5 else []
        if kind == "case":
            return kind, self.some(depth - 1), self.some(depth - 1)
        return kind, self.some(depth - 1)

    def list_(self, depth):
        x, one = self.rnd.random(), lambda: self.command(depth)
        for limit, make in ((.5, one), (.6, lambda: ("!", one())), (.7, lambda: ("&&", one(), one())),
                            (.78, lambda: ("||", one(), one())), (.84, lambda: ("||", one(), "leave")),
                            (.9, lambda: ("||", ("&&", one(), one()), self.rnd.choice((one(), "leave")))),
                            (.95, lambda: ("|", one(), one()))):
            if x < limit:
                return make()
        return "&&", one(), "leave"

    def text(self, t):
        if isinstance(t, str):
            return LEAVES if t == "leave" else self.rnd.choice(PASSES if t == "pass" else FAILS)
        if isinstance(t, list):
            return self.rnd.choice(("; ", "\n")).join(self.text(x) for x in t)
        behind = self.rnd.choice(("", "", "", " >/dev/null", " 2>&1"))
        if t[0] in "{(":
            return t[0] + " " + self.text(t[1]) + ("; }" if t[0] == "{" else " )") + behind
        if t[0] == "for":
            begin, end = self.rnd.choice((("for i in 1 2; do ", behind), ("while read -r i; do ", " <<<$'1\\n2'")))
            return begin + self.text(t[1]) + "; done" + end
        if t[0] == "if":
            other = t[3] and ("; elif " + self.text(t[3][0])[3:-4] if len(t[3]) == 1 and t[3][0][0] == "if"
                              else "; else " + self.text(t[3]))
            return "if " + self.text(t[1]) + "; then " + self.text(t[2]) + (other or "") + "; fi"
        if t[0] == "case":
            return "case $# in 0) " + self.text(t[1]) + " ;; *) " + self.text(t[2]) + " ;; esac" + behind
        return "! " + self.text(t[1]) if t[0] == "!" else self.text(t[1]) + " " + t[0] + " " + self.text(t[2])

    def meaning(self, t):
        """0 passes, 1 fails, 2 is "a && exit 1" with a false, which decides nothing.
        Sets self.unseen when a command fails and the next one simply follows."""
        if isinstance(t, str):
            if t == "leave":
                raise Left
            return int(t == "fail")
        if isinstance(t, list):
            for i, x in enumerate(t):
                code = self.meaning(x)
                self.unseen |= code == 1 and i < len(t) - 1
            return code
        if t[0] in ("(", "|"):
            codes = []
            for x in t[1:]:
                try:
                    codes.append(self.meaning(x))
                except Left:
                    codes.append(1)
            return max(codes)
        if t[0] in ("{", "case"):
            return self.meaning(t[1])
        if t[0] == "for":
            first = self.meaning(t[1])
            self.unseen |= first == 1
            return self.meaning(t[1])
        if t[0] == "if":
            branch = t[2] if self.meaning(t[1]) == 0 else t[3]
            return self.meaning(branch) if branch else 0
        code = self.meaning(t[1])
        if t[0] == "!":
            return int(code == 0)
        if t[0] == "||":
            return self.meaning(t[2]) if code else 0
        return (2 if t[2] in ("leave", "fail") else 1) if code else self.meaning(t[2])


def main():
    if not all(a.isdigit() for a in sys.argv[1:]) or len(sys.argv) > 3:
        sys.stderr.write("usage: scripts/test-verify-blocks.py [<seed> [<blocks>]]\n")
        return 2
    seed, blocks = (sys.argv[1:] + ["1", "400"][len(sys.argv) - 1:])[:2]
    rnd, cv = random.Random(int(seed)), runner()
    counts = {"refused": 0, "failed": 0, "passed": 0}
    for _ in range(int(blocks)):
        block = Block(rnd)
        text = "\n".join(block.text(x) for x in block.tree)
        try:
            wrong = block.meaning(block.tree) != 0 or block.unseen
        except Left:
            wrong = True
        try:
            cv["refuse_blind_spots"](Path(HERE), "a card", 1, text.split("\n"))
        except cv["CardVerifyError"]:
            counts["refused"] += 1
            continue
        lines, _ = cv["rewrite_block"](text.split("\n"), "9.9", False)
        ran = subprocess.run(["bash", "-s"], input=PROLOGUE + "\n".join(lines) + "\n_cv_was \"$?\"; echo THE-END\n",
                             capture_output=True, text=True, timeout=60)
        passed = "THE-END" in ran.stdout
        counts["passed" if passed else "failed"] += 1
        if passed and wrong:
            print("a failure in this block passes unseen (seed %s):\n%s" % (seed, text))
            return 1
    if min(counts.values()) * 20 < int(blocks):
        print("test-verify-blocks: a random test that looks at nothing: %s" % counts)
        return 1
    print("test-verify-blocks: no hole in %s blocks (seed %s): %s" % (blocks, seed, counts))
    return 0


if __name__ == "__main__":
    sys.exit(main())
