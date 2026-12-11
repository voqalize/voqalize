---
title: Android and Flutter apps
description: Android and Flutter apps call a Voqalize agent with one VoqalizeClient, from a session your backend starts with an sk_ key; iOS is not supported yet.
---

Call an agent from Android with `com.voqalize:voqalize-android`, or from Flutter
with `voqalize`, using a session your backend starts with an `sk_` key. iOS is
not supported yet. The Flutter package runs the Android library underneath. Both
carry the call to the Voqalize voice runtime over WebRTC and give the app one
object, `VoqalizeClient`, with the same states, events and
errors on each. The agent's face is a separate library, so a voice-only app
carries none of it.

| Platform | Call | Avatar |
|---|---|---|
| Android | `com.voqalize:voqalize-android` | `com.voqalize:voqalize-avatar` |
| Flutter on Android | `voqalize` | `voqalize_avatar` |
| Flutter on iOS, native iOS | Not yet | Not yet |

## Start the session on your server

The app never holds a Voqalize key. Your backend calls `sessions.connect` with
its `sk_` key and hands the response to the app as it is; the app passes it to
`connect`, which reads the endpoint, the token and the ICE servers from it. A
`pk_` key does not work here: a native app sends no `Origin` header, so it is
refused with `403 origin_not_allowed`.
[Connect your app](/build/connect/#from-your-server-with-an-sk_-key) shows the
request.

## Android

```kotlin
dependencies {
    implementation("com.voqalize:voqalize-android:0.1.0-beta.1")
    // The agent's face, if the app shows one. Leave it out for voice only.
    implementation("com.voqalize:voqalize-avatar:0.1.0-beta.1")
}
```

```kotlin
val client = VoqalizeClient(context, VoqalizeOptions(cameraMaxKbps = 1500))
scope.launch {
    client.events.collect { e ->
        when (e) {
            is VoqalizeEvent.Ready -> showListening()
            is VoqalizeEvent.Action -> perform(e.command, e.payloadJson)
            is VoqalizeEvent.Disconnected -> showEnded(e.by, e.reason)
            else -> {}
        }
    }
}
// `session` is the sessions.connect response from your backend, as JSON.
client.connect(session, enableMic = true, enableCamera = true)
client.sendAppEvent("screen_shown", """{"screen":"checkout"}""")
```

`state`, `agentState` and `health` are `StateFlow`s. The brain's actions arrive
as `Action` events, and `sendAppEvent` reaches your brain as a `ui-event`, held
until the agent is ready.

What the library does for you:

- **The call outlives a connection.** When the network moves (Wi-Fi to mobile
  data, a lift, a tunnel), it builds a new connection on the same microphone
  and camera, and the call stays up.
- **It keeps running with the screen off**, in a foreground service with a
  notification (`AndroidOptions.notification`).
- **Audio goes where the user expects.** It takes audio focus, mutes the
  microphone while a phone call holds it, and routes to a Bluetooth headset, a
  wired one or the speaker.
- **The camera is capped** at `cameraMaxKbps`, switches between front and
  rear, and can pause while the app is in the background.

Requirements: Android 8.0 (API 26) or later, on `arm64-v8a` or `armeabi-v7a`.
There is no `x86_64` build, so use an arm64 emulator image. Ship an App Bundle
so each phone downloads only its own native code. The app asks the user for
the microphone, and the camera for video, before it connects.

The [API reference](https://javadoc.io/doc/com.voqalize/voqalize-android)
documents every option.

## Flutter

```yaml
dependencies:
  voqalize: ^0.1.0-beta.3
  voqalize_avatar: ^0.1.0-beta.2   # the agent's face, if the app shows one
```

```dart
import 'package:voqalize/voqalize.dart';

final call = VoqalizeClient(
  options: const VoqalizeOptions(
    android: AndroidOptions(notification: CallNotification(title: 'On a call')),
  ),
);

await call.requestPermissions(camera: true);
call.events.listen((e) {
  switch (e) {
    case AgentAction(:final command, :final payload):
      perform(command, payload);
    case Disconnected(:final by, :final reason):
      showEnded(by, reason);
    default:
  }
});

final session = await yourBackend.startVoiceSession();
await call.connect(session, enableCamera: true);
await call.sendAppEvent('screen_shown', {'screen': 'checkout'});
```

The names are the Android library's: `Ready`, `AgentTranscript`, `AgentWord`,
`AgentAction`, `Disconnected(by, reason)`, and errors with a stable `code`.
`VoqalizeCameraPreview(client: call)` shows the caller's own camera. The plugin
runs on Android only for now; the
[package page](https://pub.dev/packages/voqalize) is the reference.

## The avatar on a phone

The face is drawn on the phone and kept in time with the agent's voice from
the call itself, as [in the browser](/build/avatar/). On Android it is
`AvatarView(context, client, character)`; in Flutter,
`VoqalizeAvatar(image: ..., client: call, character: 'emily')`, which shows the
still photo you supply until the face is on screen, and in its place if the
face cannot draw.

- **Name the character whose voice the agent speaks in.** There is no default:
  a face that does not match the voice is worse than none.
- **A face is downloaded the first time it is shown** and kept on the phone. It
  is not inside the library. Each release of the avatar library draws the face
  files it was released with, as a web page does with its avatar release, so a
  face changes only when the app takes a new release.
- **Build it before the call.** `AvatarView.preload(context, "emily")` on
  Android, `VoqalizeAvatar.preload('emily')` in Flutter, when the screen with
  the call button opens and again after each call. The face is then on screen
  while the call connects, not a second into the greeting.

The call libraries are BSD 2-Clause. The avatar library and its faces are not
open source: they are under the
[Voqalize Avatar Licence](https://cdn.voqalize.com/LICENSE), which allows them
only with a Voqalize call driving the face.

## Read next

- [Connect your app](/build/connect/): the request your backend makes.
- [The avatar](/build/avatar/): how the face works, and the characters.
- [Client libraries](/build/client/): the browser side.
