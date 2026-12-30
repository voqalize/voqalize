"""Tests of the three Python runners themselves (``make check-data`` runs them).

Every case in the bench ends well on Python, so no case shows that a runner
would notice a session that does not. Here each runner drives a made-up
session (``run_session`` replaced) that raises, never returns or reads its
tools twice, and the comparison is given results that are wrong in one place.

    .venv/bin/python -I python/test_runners.py
"""

from __future__ import annotations

import asyncio
import contextlib
import copy
import io
import json
import sys
import unittest
from collections.abc import Awaitable, Callable
from pathlib import Path
from typing import Any
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))

import cases_runner
import contract_runner
import stage_runner

Session = Callable[..., Awaitable[None]]


async def returns(channel: Any, **_: Any) -> None:
    """A session that ends when its socket closes."""
    with contextlib.suppress(ConnectionError):
        while True:
            await channel.recv()


async def raises(channel: Any, **_: Any) -> None:
    await returns(channel)
    raise RuntimeError("the session broke")


async def hangs(channel: Any, **_: Any) -> None:
    await returns(channel)
    await asyncio.Event().wait()


async def slow_to_end(channel: Any, **_: Any) -> None:
    """Ends by a timer: the runner must move the clock, not call it hung."""
    await returns(channel)
    await asyncio.sleep(30)


ENDINGS: dict[str, Session] = {"ok": returns, "error": raises, "hung": hangs}


class Ended(unittest.TestCase):
    """What a runner says of how the session ended."""

    def frames(self, session: Session) -> str:
        case = {"name": "x", "brain": {}, "steps": [{"close": True}]}
        with mock.patch.object(cases_runner, "run_session", session):
            return cases_runner.run_one(case)["ended"]

    def contract(self, session: Session, engine: str) -> str:
        script = {"name": "x", "hops": [], "steps": [{"user": "hi"}]}
        with mock.patch.object(contract_runner, "run_session", session):
            return contract_runner.run_one(script, engine)["ended"]

    def test_frames(self) -> None:
        for want, session in ENDINGS.items():
            assert self.frames(session) == want
        assert self.frames(slow_to_end) == "ok"

    def test_contract(self) -> None:
        for engine in contract_runner.ENGINES:
            for want, session in ENDINGS.items():
                assert self.contract(session, engine) == want
            assert self.contract(slow_to_end, engine) == "ok"

    def test_a_session_that_returns_early_is_marked(self) -> None:
        async def at_once(channel: Any, **_: Any) -> None:
            await channel.recv()

        case = {"name": "x", "steps": [{"send": {"session_start": {}}}, {"close": True}]}
        with mock.patch.object(cases_runner, "run_session", at_once):
            steps = cases_runner.run_one(case)["steps"]
        assert [s.get("returned", False) for s in steps] == [True, False]


class Contract(unittest.TestCase):
    def test_tools_read_is_counted(self) -> None:
        async def reads_twice(channel: Any, *, brain: Callable[[], Any], **_: Any) -> None:
            b = brain()
            with contextlib.suppress(ConnectionError):
                await channel.recv()  # session_start
                while await channel.recv():
                    _ = (b.tools, b.tools)

        script = {"name": "x", "hops": [], "steps": [{"user": "hi"}, {"append_note": "n"}]}
        for engine in contract_runner.ENGINES:
            with mock.patch.object(contract_runner, "run_session", reads_twice):
                steps = contract_runner.run_one(script, engine)["steps"]
            assert [s["tools_read"] for s in steps] == [0, 2, 0]

    def test_raised_names_its_class(self) -> None:
        def refuse(*_: Any) -> list[str]:
            raise LookupError("no such tool")

        script = {"name": "x", "hops": [], "steps": [{"declare": True}, {"user": "hi"}]}
        with (
            mock.patch.object(contract_runner, "run_session", returns),
            mock.patch.object(contract_runner, "declare_tools", refuse),
        ):
            steps = contract_runner.run_one(script, "openai")["steps"]
        assert steps[1]["raised"] == "LookupError: no such tool"
        assert "raised" not in steps[2]

    def test_a_digest_tells_runs_apart(self) -> None:
        run = {"name": "x", "engine": "gemini", "steps": [{"n": 1}], "ended": "ok"}
        same = {"ended": "ok", "steps": [{"n": 1}], "engine": "gemini", "name": "x"}
        assert contract_runner.digest(run) == contract_runner.digest(same)
        for other in ({"n": 1.0}, {"n": 2}, {}):
            assert contract_runner.digest(run) != contract_runner.digest({**run, "steps": [other]})
        old = {"source": "a", "runs": {"x.gemini": "1", "gone.gemini": "1"}}
        new = {"source": "b", "runs": {"x.gemini": "2", "new.gemini": "1"}}
        assert contract_runner.stale(old, copy.deepcopy(old)) == []
        assert len(contract_runner.stale(old, new)) == 4

    def test_check_fails_on_another_run(self) -> None:
        run = {"name": "x", "engine": "gemini", "steps": [], "ended": "ok"}
        recorded = mock.Mock()
        recorded.read_text.return_value = json.dumps(contract_runner.digests([run]))
        for got, want in ((run, 0), ({**run, "ended": "error"}, 1)):
            with (
                mock.patch.object(contract_runner, "DIGESTS", recorded),
                mock.patch.object(contract_runner, "load_scripts", return_value=[{"name": "x"}]),
                mock.patch.object(contract_runner, "engines_of", return_value=["gemini"]),
                mock.patch.object(contract_runner, "run_one", return_value=got),
            ):
                assert out_of(contract_runner.main, "--check") == want


class Settling(unittest.TestCase):
    def test_three_quiet_looks_in_a_row(self) -> None:
        class Loop(cases_runner.VirtualLoop):
            looks: list[bool]  # what busy() says next, last first

            def busy(self) -> bool:
                return self.looks.pop()

        loop = Loop()
        try:
            loop.looks = [False, False, False, True, False, False]
            loop.run_until_complete(cases_runner.settle())
            assert loop.looks == []
        finally:
            loop.close()

    def test_a_chain_of_callbacks_and_timers(self) -> None:
        done: list[float] = []

        async def chain() -> None:
            loop = asyncio.get_running_loop()
            for _ in range(20):
                await asyncio.sleep(0)
            done.append(loop.time())
            await asyncio.sleep(1)
            await asyncio.sleep(2)
            done.append(loop.time())

        async def main() -> None:
            task = asyncio.create_task(chain())
            await cases_runner.settle()
            assert done == [0.0]
            await cases_runner.advance(2.5)
            assert done == [0.0]
            await cases_runner.advance(1)
            assert done == [0.0, 3.0]  # each timer at its own time
            await task

        loop = cases_runner.VirtualLoop()
        try:
            loop.run_until_complete(main())
        finally:
            loop.close()


def out_of(main: Callable[[], int], *args: str) -> int:
    with (
        mock.patch.object(sys, "argv", ["runner", *args]),
        contextlib.redirect_stdout(io.StringIO()),
    ):
        return main()


class Comparison(unittest.TestCase):
    """One thing wrong at a time, each found, and the exit code says so."""

    def test_frames(self) -> None:
        expect: dict[str, Any] = {
            "frames": [{"end": {}}],
            "log": ["[a] 1", "[a] 2", "[b] 1"],
            "returned": True,
        }
        case = {"name": "x", "steps": [{"close": True, "expect": expect}]}
        right: dict[str, Any] = {"name": "x", "steps": [copy.deepcopy(expect)], "ended": "ok"}
        assert cases_runner.differences(case, right) == []
        other_streams = copy.deepcopy(right)
        other_streams["steps"][0]["log"] = ["[b] 1", "[a] 1", "[a] 2"]
        assert cases_runner.differences(case, other_streams) == []
        wrong: list[dict[str, Any]] = [{**right, "ended": "hung"}]
        for key, value in {
            "frames": [],
            "log": ["[a] 2", "[a] 1", "[b] 1"],
            "returned": False,
        }.items():
            wrong.append({**right, "steps": [{**expect, key: value}]})
        for got in wrong:
            assert len(cases_runner.differences(case, got)) == 1, got
            self.exits(cases_runner, case, got, 1)
        self.exits(cases_runner, case, right, 0)

    def test_stage(self) -> None:
        expect: dict[str, Any] = {"events": ["say a", "say b"], "log": ["INFO x"]}
        case = {"name": "x", "steps": [{"turn": {}, "expect": expect}]}
        right: dict[str, Any] = {"name": "x", "steps": [copy.deepcopy(expect)]}
        assert stage_runner.differences(case, right) == []
        for key, value in {"events": ["say b", "say a"], "log": []}.items():
            got = {"name": "x", "steps": [{**expect, key: value}]}
            assert len(stage_runner.differences(case, got)) == 1, got
            self.exits(stage_runner, case, got, 1)
        self.exits(stage_runner, case, right, 0)

    def exits(self, runner: Any, case: dict[str, Any], got: dict[str, Any], want: int) -> None:
        with (
            mock.patch.object(runner, "load_cases", return_value=[case]),
            mock.patch.object(runner, "run_one", return_value=got),
        ):
            assert out_of(runner.main) == want


if __name__ == "__main__":
    cases_runner.quiet()
    unittest.main()
