import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:voqalize/voqalize.dart';

import 'phone.dart';
import 'records.dart';
import 'state.dart';

/// Where the app gets a session: a URL that answers a POST with the body
/// `sessions.connect` returned, from a backend holding the `sk_` key
/// (`tool/mint_server.dart` is one for development).
const mintUrl = String.fromEnvironment('MINT_URL', defaultValue: 'http://10.0.2.2:8787/session');

/// Or, for a demo build, a publishable key and its agent, so the app mints
/// its own sessions. A `pk_` is only accepted with an `Origin` from its allowed
/// list, and an app sends none of its own, so the app sends [origin]. Anyone
/// holding the APK holds this key: keep it to demos, and give it to a build
/// with `--dart-define-from-file`, never in a committed file.
const publishableKey = String.fromEnvironment('VOQALIZE_PUBLISHABLE_KEY');
const agentId = String.fromEnvironment('VOQALIZE_AGENT_ID');
const origin = String.fromEnvironment('VOQALIZE_ORIGIN');
const connectUrl = String.fromEnvironment(
  'VOQALIZE_API',
  defaultValue: 'https://signal.voqalize.com/api/v1/sessions.connect',
);

/// The face Priya's voice is cast with, downloaded the first time it is shown.
const character = 'priya';

/// An app message is capped at 64 KB; the records go in parts under that.
const _partBytes = 48 * 1024;

/// How long a session request may take before the app gives up on it.
const _mintTimeout = Duration(seconds: 15);

/// After `end_call`, how long Priya's goodbye may play before the app hangs
/// up regardless.
const _goodbyeBackstop = Duration(seconds: 12);

/// The call with Priya: one for the whole app, so it lives across screens.
class Voice extends ChangeNotifier {
  Voice(this.crm, this.phone);

  final Crm crm;
  final Phone phone;

  /// A call the agent asked to log before Priya was on: told to her once
  /// she is.
  PhoneCall? _toLog;

  final client = VoqalizeClient(
    options: const VoqalizeOptions(
      android: AndroidOptions(
        notification: CallNotification(title: 'Priya', text: 'On a call with your CRM'),
      ),
    ),
  );
  final _subscriptions = <StreamSubscription<Object?>>[];

  VoqalizeState state = VoqalizeState.disconnected;
  bool speaking = false;
  bool ready = false;

  /// From the tap until the call connects or fails: asking for the
  /// microphone, getting a session, connecting.
  bool starting = false;

  /// The person has finished and Priya has not started answering.
  bool thinking = false;

  /// Whether the microphone is sending, as the call reports it: a phone call
  /// or another app can take it without a tap here.
  bool micOn = true;

  Timer? _hangUp;

  /// The last thing Priya said, and the last thing she heard, for the caption.
  String said = '';
  String heard = '';
  String? problem;

  bool get live => state != VoqalizeState.disconnected;

  /// What the call is doing, in a few words, while there is nothing else to show.
  String get status => switch (state) {
    VoqalizeState.connecting => 'Connecting…',
    VoqalizeState.reconnecting => 'Reconnecting…',
    _ when !ready => 'Connecting…',
    _ when thinking => 'Thinking…',
    _ => '',
  };

  void _log(String what) => debugPrint('VOQ-CRM $what');

  Future<void> start() async {
    if (live || starting) return;
    starting = true;
    problem = null;
    said = '';
    heard = '';
    notifyListeners();
    if (_subscriptions.isEmpty) _listen();
    try {
      // The session is asked for while the permission prompt is up: it costs
      // nothing if the person says no, and saves a round trip if they say yes.
      final session = _mint();
      // Handled below once the permission is in; this keeps a failure that
      // lands while the prompt is still up from counting as unhandled.
      unawaited(session.then<void>((_) {}, onError: (Object _) {}));
      if (!await client.requestPermissions()) {
        problem = 'Priya needs the microphone. Allow it in Settings, then try again.';
        return;
      }
      final body = await session;
      _log('session ${body['session_id']}');
      await client.connect(body);
    } on _MintFailed catch (e) {
      _log('mint failed $e');
      problem = e.toString();
    } catch (e) {
      _log('connect failed $e');
      problem = 'Could not reach Priya. Check your connection and try again.';
    } finally {
      starting = false;
      notifyListeners();
    }
  }

  Future<void> stop() async {
    _hangUp?.cancel();
    if (!live) return;
    try {
      await client.disconnect();
    } on Object catch (e) {
      _log('disconnect failed $e');
    }
  }

  Future<void> toggleMic() async {
    if (!live) return;
    try {
      await client.enableMic(!client.micEnabled);
      micOn = client.micEnabled;
    } on Object catch (e) {
      _log('mic toggle failed $e');
    }
    notifyListeners();
  }

  void dismissProblem() {
    problem = null;
    notifyListeners();
  }

  Future<Map<String, Object?>> _mint() async {
    final http = HttpClient()..connectionTimeout = _mintTimeout;
    try {
      return await _request(http).timeout(_mintTimeout);
    } on TimeoutException {
      throw const _MintFailed('Priya took too long to answer. Check your connection and try again.');
    } on SocketException {
      throw const _MintFailed('Could not reach Priya. Check your connection and try again.');
    } finally {
      http.close(force: true);
    }
  }

  Future<Map<String, Object?>> _request(HttpClient http) async {
    final direct = publishableKey.isNotEmpty;
    final request = await http.postUrl(Uri.parse(direct ? connectUrl : mintUrl));
    if (direct) {
      request.headers
        ..set(HttpHeaders.authorizationHeader, 'Bearer $publishableKey')
        ..set('origin', origin)
        ..contentType = ContentType.json;
      request.write(jsonEncode({'agent_id': agentId}));
    }
    final response = await request.close();
    final body = await response.transform(utf8.decoder).join();
    if (response.statusCode == 200) return jsonDecode(body) as Map<String, Object?>;
    _log('mint ${response.statusCode} $body');
    throw _MintFailed(switch (response.statusCode) {
      429 => 'Too many calls just now. Try again in a minute.',
      503 => 'Priya is not set up on this server yet.',
      401 || 403 => 'This app is not allowed to call Priya. Check its key.',
      _ => 'Priya is unavailable right now. Try again shortly.',
    });
  }

  void _listen() {
    _subscriptions
      ..add(
        client.states.listen((s) {
          state = s;
          if (!live) {
            ready = false;
            speaking = false;
            thinking = false;
            micOn = true;
            _hangUp?.cancel();
            crm.report = null;
          }
          notifyListeners();
        }),
      )
      ..add(client.events.listen(_onEvent));
  }

  void _onEvent(VoqalizeEvent e) {
    switch (e) {
      case Ready(:final rejoined):
        _log('ready${rejoined ? ' (rejoined)' : ''}');
        ready = true;
        crm.report = _send;
        _sendRecords();
        // Where the person already is, the half-typed form included, so Priya
        // starts from the screen they see, and after a reconnect, from where
        // they got to.
        _send('screen_synced', crm.snapshot());
        unawaited(sendCalls());
        if (_toLog case final call?) {
          _toLog = null;
          _send('call_to_log', {'call': call.toWire()});
        }
      case AgentStateChanged(:final agentState):
        speaking = agentState == AgentState.speaking;
        if (speaking) thinking = false;
      case UserStartedSpeaking():
        thinking = false;
      case UserStoppedSpeaking():
        thinking = true;
      case AgentStartedSpeaking():
        thinking = false;
        heard = '';
      case AgentStoppedSpeaking():
        if (_hangUp != null) {
          _hangUp!.cancel();
          _hangUp = null;
          unawaited(stop());
        }
      case AgentTranscript(:final text):
        said = text;
      case UserTranscript(:final text, :final isFinal):
        heard = text;
        if (isFinal) _log('heard $text');
      case AgentAction(:final command, :final payload):
        try {
          _onCommand(command, payload);
        } on Object catch (e) {
          // A move this build does not understand is skipped, never the call.
          _log('command $command failed $e');
        }
      case InputsChanged(:final mic):
        micOn = mic;
      case CallError(:final error):
        _log('error $error');
        problem = 'The call hit a problem: ${error.message}';
      case Disconnected(:final by, :final reason, :final error):
        _log('disconnected by ${by.name}: $reason');
        if (by == EndedBy.error || error != null) {
          problem = 'The call dropped. Tap Ask Priya to start again.';
        } else if (by == EndedBy.server) {
          problem = 'The call ended.';
        }
      default:
        return;
    }
    notifyListeners();
  }

  /// One move from the brain (CONTRACT.md, "Brain → app").
  void _onCommand(String command, Map<String, Object?> p) {
    _log('command $command ${jsonEncode(p)}');
    Kind kind() => kindOf('${p['kind']}');
    switch (command) {
      case 'go_to':
        crm.goTo(p['screen'] == 'properties' ? Kind.property : Kind.lead, By.voice);
      case 'show_leads':
        crm.show(Kind.lead, [for (final id in p['ids']! as List) '$id'], '${p['label'] ?? ''}');
      case 'show_properties':
        crm.show(Kind.property, [for (final id in p['ids']! as List) '$id'], '${p['label'] ?? ''}');
      case 'open_record':
        crm.open(kind(), '${p['id']}', By.voice);
      case 'new_record':
        crm.startNew(kind(), By.voice, (p['values'] as Map?)?.cast<String, Object?>() ?? const {});
      case 'set_fields':
        crm.setFields(kind(), (p['values'] as Map?)?.cast<String, Object?>() ?? const {});
      case 'save_form':
        crm.save();
      case 'update_record':
        crm.update(kind(), '${p['id']}', (p['values'] as Map?)?.cast<String, Object?>() ?? const {});
      case 'end_call':
        // Priya says goodbye in the same turn: hang up once it has played.
        _hangUp?.cancel();
        _hangUp = Timer(_goodbyeBackstop, () {
          _hangUp = null;
          unawaited(stop());
        });
    }
  }

  /// The phone's latest calls, for Priya to add or log them by voice.
  Future<void> sendCalls() async {
    if (!ready) return;
    final calls = await phone.recent();
    _send('calls_loaded', {
      'calls': [for (final c in calls) c.toWire()],
      'allowed': phone.allowed ?? false,
    });
  }

  /// The agent tapped "Log it" on [call]: Priya hears which call, now or as
  /// soon as she is on.
  Future<void> logCall(PhoneCall call) async {
    if (ready) {
      _send('call_to_log', {'call': call.toWire()});
      return;
    }
    _toLog = call;
    await start();
    if (!live) _toLog = null;
  }

  void _send(String event, Map<String, Object?> payload) {
    if (!ready) return;
    _log('event $event');
    client.sendAppEvent(event, payload).catchError((Object e) {
      _log('send $event failed $e');
    });
  }

  /// Every record, in parts that fit an app message.
  void _sendRecords() {
    var leads = <CrmRecord>[], properties = <CrmRecord>[];
    var size = 0;
    void flush() {
      _send('records_loaded', {'leads': leads, 'properties': properties});
      leads = [];
      properties = [];
      size = 0;
    }

    for (final (kind, r) in [
      for (final r in crm.leads.values) (Kind.lead, r),
      for (final r in crm.properties.values) (Kind.property, r),
    ]) {
      final bytes = utf8.encode(jsonEncode(r)).length;
      if (size + bytes > _partBytes) flush();
      (kind == Kind.lead ? leads : properties).add(r);
      size += bytes;
    }
    flush();
  }

  @override
  void dispose() {
    _hangUp?.cancel();
    for (final s in _subscriptions) {
      s.cancel();
    }
    client.dispose();
    super.dispose();
  }
}

/// Why the app could not get a session, in words for the person holding it.
class _MintFailed implements Exception {
  const _MintFailed(this.message);
  final String message;

  @override
  String toString() => message;
}
