"""Report marginal gas for the Stele signature and quorum tests."""

import re
import subprocess
from pathlib import Path


def measurements(output):
    totals = {}
    pending = None
    for line in output.splitlines():
        passed = re.match(r"--- PASS:\s+(TestGas(?:Ed|Quorum)[123])\b", line)
        if passed:
            pending = passed[1]
        elif line.startswith(("=== RUN", "--- SKIP", "--- FAIL")):
            pending = None
        elif pending and (gas := re.fullmatch(r"--- GAS:\s+(\d+)\s*", line)):
            totals[pending] = int(gas[1])
            pending = None

    for family, label in (("Ed", "3 Ed25519 signatures"), ("Quorum", "3-of-5 quorum")):
        names = [f"TestGas{family}{i}" for i in range(1, 4)]
        for name in names:
            if name not in totals:
                raise SystemExit(f"Missing gas measurement for {name}")
        a, b, c = (totals[name] for name in names)
        if b <= a or b - a != c - b:
            raise SystemExit(f"Inconsistent gas increments for {family}: {a}, {b}, {c}")
        yield f"{label:<24} {a:>12,} {b:>12,} {c:>12,} {b-a:>12,}"


if __name__ == "__main__":
    result = subprocess.run(
        ["gno", "test", "-v", "-run", "^TestGas", "./r/stele"],
        cwd=Path(__file__).resolve().parents[1] / "realm",
        stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True,
    )
    if result.returncode:
        raise SystemExit(result.stdout)
    rows = list(measurements(result.stdout))
    print(f"{'Local VM gas':<24} {'1 run':>12} {'2 runs':>12} {'3 runs':>12} {'Increment':>12}")
    print(*rows, sep="\n")
