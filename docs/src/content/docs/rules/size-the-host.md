---
title: Size your brain's host
description: A burst of brain_disconnected on one agent means your brain died first (one ran out of memory at 2 GiB with 40 calls per instance); measure memory per live session and set concurrency below it.
---

When every live call of one agent ends at once with `brain_disconnected`, look at your host first. Measure memory per live session under real calls, then set the host's memory and per-instance concurrency so peak use stays under the limit with room to spare.

**Why:** On 2026-12-05 and again on 2026-12-06, every live call of one customer's agent ended together with `brain_disconnected`, on every Voqalize voice host, with no deploy at either time. The customer's brain ran on a serverless container with 2 GiB of memory, one CPU and 40 concurrent calls per instance. The host killed it with signal 9. Its memory had climbed about 4% a minute to the limit while CPU sat near 10%. A killed container drops every call it holds, so a memory problem on one instance looks like an outage on the whole agent.

**How to apply:**

- Recognize the shape: many sessions of one agent end within seconds with `end_reason` `brain_disconnected`, and other agents are fine. See [Troubleshooting](/operate/troubleshooting/).
- Check the host's own record at that minute: restarts, the exit signal (9 is the kernel's out-of-memory kill) and memory utilization.
- Measure memory per live session under real or recorded calls, and watch whether it falls after the sessions end. Growth that outlives a session is a leak. Growth that scales with sessions is a sizing problem.
- Set the instance's memory and its concurrency from the measurement: concurrency times peak memory per session, plus the baseline, under the limit.
- If CPU runs out before memory, a Python process has filled its one core: run more workers or instances, or [write the brain in Go](/build/go-sdk/#what-we-measured), which took a little over a third of the CPU per call in our test.
- Turn on [redial](/rules/redial/) so a killed instance's calls are dialled again onto another one.
- Log memory beside the live session count, so the next burst has a graph.

```python
import asyncio
import contextlib
import resource
from collections.abc import AsyncIterator

from fastapi import FastAPI
from loguru import logger

live_sessions = 0  # add 1 around run_session in your route, and take 1 off in a finally


def peak_rss_mib() -> float:
    # ru_maxrss is KiB on Linux and bytes on macOS; this reads Linux.
    return resource.getrusage(resource.RUSAGE_SELF).ru_maxrss / 1024


async def report_memory() -> None:
    while True:
        logger.info("brain host: {} live sessions, peak rss {:.0f} MiB", live_sessions, peak_rss_mib())
        await asyncio.sleep(30)


@contextlib.asynccontextmanager
async def lifespan(app: FastAPI) -> AsyncIterator[None]:
    task = asyncio.create_task(report_memory())
    try:
        yield
    finally:
        task.cancel()


app = FastAPI(lifespan=lifespan)
```

Peak RSS never falls, so read it as the high-water mark and compare it with the limit. For the current figure, read the host's own memory metric.

Related: [Turn on redial before you redeploy](/rules/redial/) · [Health first](/rules/health-first/) · [Deploy the brain](/build/hosting/) · [Troubleshooting](/operate/troubleshooting/) · [Production checklist](/operate/production/)
