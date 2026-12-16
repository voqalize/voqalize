---
title: Client libraries
description: In the browser, install `@pipecat-ai/client-js` and `@voqalize/client-transport`, which bundles the WebRTC transport and owns the microphone, camera and audio.
---

In the browser, install `@pipecat-ai/client-js` and `@voqalize/client-transport`.
The transport handles the microphone, camera, screen share and the agent's audio,
and bundles `SmallWebRTCTransport`, so there is nothing else to
install. Your server installs neither: the Python SDK depends on none of it.

## Install

```bash
pnpm add @pipecat-ai/client-js @voqalize/client-transport@0.5.0
```

```ts
import { PipecatClient } from "@pipecat-ai/client-js";
import { createVoqalizeTransport } from "@voqalize/client-transport";

const client = new PipecatClient({
  transport: createVoqalizeTransport(),
  enableMic: true,
});
```

Do not also install `@pipecat-ai/small-webrtc-transport`: a second copy conflicts
with the one the transport bundles, which it re-exports as
`SmallWebRTCTransport`. `client.connect(params)` takes the body
`sessions.connect` returns.
[Connect your app](/build/connect/) has that request and the one line of glue
around it.

### A page with no bundler

A plain HTML page can load both packages from the esm.sh CDN with an import
map, and needs no build step. Both packages ship ES modules, and esm.sh resolves
their own imports. `?external=@pipecat-ai/client-js` makes the transport use the
page's copy of the client rather than a second one:

```html
<script type="importmap">
{
  "imports": {
    "@pipecat-ai/client-js": "https://esm.sh/@pipecat-ai/client-js@^1.13.0",
    "@voqalize/client-transport": "https://esm.sh/@voqalize/client-transport@0.5.0?external=@pipecat-ai/client-js"
  }
}
</script>
<script type="module">
  import { PipecatClient } from "@pipecat-ai/client-js";
  import { createVoqalizeTransport } from "@voqalize/client-transport";

  const client = new PipecatClient({
    transport: createVoqalizeTransport(),
    enableMic: true,
  });
</script>
```

From there the page is the same as one built with a bundler. Serve it from a
web server, on `http://localhost` or `https://`, and do not open it as a
`file://` path: a `file://` page has a null origin, which no `pk_` origin list
accepts and which a CORS policy on your own server should not allow either.

## What `@voqalize/client-transport` does

It connects your client to the session over WebRTC and handles the media
itself. It is MIT and [public](https://github.com/voqalize/voqalize-client-transport).

- **Loads nothing from a third party.** It uses `navigator.mediaDevices` only, and
  no script is fetched from another origin into your page.
- **Recovers a session that goes quiet:** a microphone lost on reconnect, a
  device unplugged mid-sentence, blocked autoplay, an Android element that stops
  playing. The package's
  [FINDINGS](https://github.com/voqalize/voqalize-client-transport/blob/main/docs/FINDINGS.md)
  records each measurement.
- **Keeps a session across a page load** with `keepAcrossPageLoads: true`.
  [Connect your app](/build/connect/#keeping-a-call-across-a-page-load) has the
  code.

`createVoqalizeTransport(options?)` takes the `SmallWebRTCTransport` options plus
these of its own:

| Option | Default | What it does |
|---|---|---|
| `mediaManager` | A new `VoqalizeMediaManager` | Pass your own instance when your app needs a reference to it, for example to bind an audio element before the transport exists. |
| `keepAcrossPageLoads` | `false` | Remember this tab's session so `connect()` with no arguments rejoins it after a reload. Adds the read-only `transport.hasLiveCall`. |

## Tell the user what is wrong with the call

`onCallHealthChanged` on the media manager reports a blocked or silent
microphone, a dead camera, the speaker, the screen share and the connection,
with the fixes a UI can offer. It calls the listener at once with the current
state and again on every change, and works before `connect()`, so a join screen
can catch a blocked microphone before the greeting.

```ts
import { VoqalizeMediaManager, createVoqalizeTransport } from "@voqalize/client-transport";

const mediaManager = new VoqalizeMediaManager();
const transport = createVoqalizeTransport({ mediaManager });

const stop = mediaManager.onCallHealthChanged(({ mic, connection }) => {
  if (mic.state === "failed") showMicHelp(mic.problem, mic.fixes);
  if (connection.state === "disconnected" && connection.reason === "unreachable") {
    showNetworkHelp();
  }
});
```

The lists of states and problems are open: give each `switch` a default that
shows something generic. The package's
[README](https://github.com/voqalize/voqalize-client-transport#know-what-is-wrong-with-the-call)
has every state.

## The client

What a Voqalize page calls on the client:

- `client.connect(params)` starts the session with the body `sessions.connect`
  returned. It resolves when `RTVIEvent.BotReady` fires, and from then on the
  client can send.
- `client.disconnectBot()` ends the session at once, and `client.disconnect()`
  closes the connection.
- `sendUIEvent(name, payload)` sends the brain an
  [app event](/build/brain/context/). It throws before `RTVIEvent.BotReady`, so
  send from a handler that runs after `connect` resolves.
- `client.sendText(…)` sends a typed message. Voqalize commits it as a user turn,
  so your brain answers it in `on_user_message`.
- `client.on(RTVIEvent.UICommand, …)` receives the brain's
  [actions](/build/brain/actions/) as `{ command, payload }`.

In React, from `@pipecat-ai/client-react`:

- `useUICommandHandler` receives one action by name.
- `usePipecatConversation` gives the transcript.

`@pipecat-ai/client-react` and `@pipecat-ai/voice-ui-kit` are optional.
[RTVI messages](/reference/rtvi/) lists which message types cross to your brain.

[The avatar](/build/avatar/) is `@voqalize/avatar`, which takes the client you
already have and renders from the same session's messages.

## Mobile apps

An Android app uses `com.voqalize:voqalize-android`, and a Flutter app the `voqalize`
package; both start from a session your backend minted with an `sk_` key.
[Android and Flutter apps](/build/mobile/) covers them, with the avatar on a
phone. iOS and React Native are not supported yet. `@voqalize/client-transport`
and `keepAcrossPageLoads` are web only.

## Versions

| Package | Version |
|---|---|
| `@voqalize/client-transport` | `0.5.0`, pinned exactly ([CHANGELOG](https://github.com/voqalize/voqalize-client-transport/blob/main/CHANGELOG.md)); bundles `@pipecat-ai/small-webrtc-transport` |
| `@pipecat-ai/client-js` | `>=1.13.0 <2` (the transport's only peer) |
| `voqalize-agent-sdk` (your server) | `==0.18.0`; installs websockets, protobuf, pydantic, a JWT library and loguru |

## Read next

- [Connect your app](/build/connect/): the request, both keys, and the one line you write.
- [RTVI messages](/reference/rtvi/): what crosses between page and brain.
- [Android and Flutter apps](/build/mobile/): the native clients.
