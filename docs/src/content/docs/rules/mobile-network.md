---
title: On mobile, check the network first
description: A weak uplink makes Voqalize mishear, so check the connection before your code; read the client's call health and tell the user when the uplink is poor.
---

When a call on a phone mishears or breaks up, look at the connection before your brain's code. Read the client's call health, and tell the user when their uplink is poor, because nothing in your brain can fix it.

**Why:** On 2026-12-05 a call on mobile data lost between 34% and 74% of inbound audio packets, and the transcript was gibberish. The phone had moved its uplink onto a weak 5G leg while its downlink stayed on LTE, so the round trip was about 2 seconds. The retransmission window is 1.5 seconds, and Opus forward error correction is on, but neither recovers audio at that round trip and loss. The next call from the same phone, on LTE alone, was clean. Nothing in the brain, the prompt or the model was involved, and an app cannot choose which radio a phone uses, so the levers are to detect it and to say so.

**How to apply:**

- Suspect the network first when a mobile call mishears, drops words or breaks up while the same brain is fine on Wi-Fi. Read the session back before you change the prompt ([Reading a call back](/operate/reading-a-call/)).
- On the web, subscribe to `onCallHealthChanged` on the media manager, before `connect()`. It calls you at once with the current state and again on every change. `connection.uplink` and `connection.downlink` are each one of `good`, `fair`, `poor`, `bad` or `unknown`.
- On Android, read the client's `health` `StateFlow` ([Mobile](/build/mobile/)).
- When `uplink` is `poor` or `bad`, tell the user in your own UI and suggest a fix: switch to Wi-Fi or move to a place with better signal. Keep it a notice, not a block, because the call can recover.
- Treat `connection.state` of `reconnecting` as a pause, and `disconnected` with reason `unreachable` as the end.
- Test with a throttled link. A clean office network will never show this.

```ts
import { VoqalizeMediaManager, createVoqalizeTransport } from "@voqalize/client-transport";

const mediaManager = new VoqalizeMediaManager();
const transport = createVoqalizeTransport({ mediaManager });

const stop = mediaManager.onCallHealthChanged(({ connection }) => {
  const weak = connection.uplink === "poor" || connection.uplink === "bad";
  showNetworkNotice(
    connection.state === "reconnecting"
      ? "Reconnecting..."
      : weak
        ? "Your connection is weak, so I may mishear you. Try Wi-Fi."
        : null,
  );
});
```

The lists of states are open: give each `switch` a default that shows something generic.

Related: [Health first](/rules/health-first/) · [Test in text, then dial](/rules/test-in-text/) · [Mobile](/build/mobile/) · [Tell the user what is wrong with the call](/build/client/#tell-the-user-what-is-wrong-with-the-call)
