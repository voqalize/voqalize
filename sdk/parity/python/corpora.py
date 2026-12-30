"""Regenerate corpora/: data Python wrote about itself, for other languages' tests.

    .venv/bin/python python/corpora.py            # writes the files
    .venv/bin/python python/corpora.py --check    # exit 1 if one is stale

Each file has its generator script beside it. This runs them all with the
interpreter it runs under, which must have the pinned SDK (PIN). Every file
comes out byte for byte the same for one pin, except brainjwt's: that one holds
new keys each time, so ``--check`` asks the SDK about the committed keys and
tokens instead, and a plain run leaves it alone.
"""

from __future__ import annotations

import argparse
import difflib
import gzip
import os
import subprocess
import sys
import tempfile
from collections.abc import Callable
from pathlib import Path

CORPORA = Path(__file__).resolve().parents[1] / "corpora"

# The named models of each types/ fixture, in the order schema.py prints them.
SCHEMAS = {
    "screen": ["ShowTable", "Dismiss", "OpenURL", "RowPicked", "FilterChanged", "Ping"],
    "rev1": ["PlaceOrder", "HTTPRequestSent", "Get2FACode", "TreeChanged"],
    "rev2": ["SetTheme", "ModeChanged"],
    "rev3": ["Ping", "Show", "Clicked", "Typed"],
    "tags": ["AddItem", "BasketShown", "BasketEdited"],
}


def run(argv: list[str], cwd: Path = CORPORA) -> bytes:
    env = {k: v for k, v in os.environ.items() if not k.startswith("VOQAL")}
    done = subprocess.run([sys.executable, "-B", *argv], cwd=cwd, env=env, capture_output=True)
    if done.returncode != 0:
        raise SystemExit(f"{' '.join(argv)} failed ({done.returncode}):\n{done.stderr.decode()}")
    return done.stdout


def printed(script: str, *args: str) -> Callable[[Path], bytes]:
    """A script that prints the file."""
    return lambda _: run([script, *args])


def beside(script: str) -> Callable[[Path], bytes]:
    """A script that writes the file beside itself: what it wrote, with the
    committed file put back."""

    def make(target: Path) -> bytes:
        before = target.read_bytes() if target.exists() else None
        try:
            run([script])
            return target.read_bytes()
        finally:
            if before is not None:
                target.write_bytes(before)

    return make


def to_path(script: str) -> Callable[[Path], bytes]:
    """A script that writes the file it is named."""

    def make(target: Path) -> bytes:
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / target.name
            run([script, str(out)])
            return out.read_bytes()

    return make


def types_cli(module: str) -> Callable[[Path], bytes]:
    return lambda _: run(["-m", "voqalize.sdk.cli", "types", module], CORPORA / "types" / "py")


def schema(module: str, names: list[str]) -> Callable[[Path], bytes]:
    return lambda _: run(["schema.py", module, *names], CORPORA / "types" / "py")


FILES: dict[str, Callable[[Path], bytes]] = {
    "app_events/pydantic.json": printed("app_events/gen.py"),
    "callguard/cases.json": printed("callguard/gen_cases.py"),
    "callguard/spoken.json": printed("callguard/gen_spoken.py"),
    "conformance/golden.json": printed("conformance/golden.py"),
    "field_tags/python.json": printed("field_tags/gen.py"),
    "gemini_requests/python.json": beside("gemini_requests/probe.py"),
    "openai_requests/python_requests.json": printed("openai_requests/python_requests.py"),
    "pyjson/dumpwith.json": printed("pyjson/gen_dumpwith.py"),
    "pyjson/python_table.json": beside("pyjson/gen_python_table.py"),
    "pyunicode/cases.json": printed("pyunicode/oracle.py", "cases"),
    "stage/cu/python.json.gz": to_path("stage/cu/python.py"),
    "stage/spec_corpus.json": printed("stage/spec_corpus.py"),
    "stage/stage.schema.json": printed("-m", "voqalize.sdk.cli", "stage", "schema"),
    "tool_args/pydantic.json": printed("tool_args/gen.py"),
    "tool_output/python.json": printed("tool_output/gen.py"),
    **{f"types/{n}.ts": types_cli(f"{n}.actions") for n in SCHEMAS},
    **{f"types/{n}.schema.json": schema(f"{n}.actions", names) for n, names in SCHEMAS.items()},
}


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--check", action="store_true", help="write nothing; exit 1 if a file is stale")
    args = ap.parse_args()
    stale = 0
    for name, make in FILES.items():
        path = CORPORA / name
        want = path.read_bytes() if path.exists() else b""
        got = make(path)
        # The bytes zlib writes differ between builds of it: a .gz is compared unpacked.
        if got == want or (
            name.endswith(".gz") and want and gzip.decompress(got) == gzip.decompress(want)
        ):
            print(f"same  {name}")
        elif args.check:
            stale += 1
            print(f"STALE {name}")
            if not name.endswith(".gz"):
                a, b = want.decode().splitlines(), got.decode().splitlines()
                diff = difflib.unified_diff(a, b, "committed", "python now", lineterm="", n=0)
                for line in list(diff)[:8]:
                    print(f"      {line[:200]}")
        else:
            path.write_bytes(got)
            print(f"wrote {name}")
    if args.check:
        run(["brainjwt/gen_python_cases.py", "--check"])
        print("same  brainjwt/python_cases.json (its keys and tokens, asked again)")
    if stale:
        print(f"{stale} stale: run make corpora", file=sys.stderr)
    return 1 if stale else 0


if __name__ == "__main__":
    sys.exit(main())
