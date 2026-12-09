import 'dart:async';
import 'dart:convert';

import 'package:material_ui/material_ui.dart';
import 'package:voqalize_avatar/voqalize_avatar.dart';

import 'phone.dart';
import 'records.dart';
import 'screens.dart';
import 'state.dart';
import 'voice.dart';

// Shown until the face draws: a clear pixel, since the example ships no
// character photo (doc/native/DECISIONS.md, "No character art in the plugin").
final _clear = MemoryImage(
  base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=='),
);

/// The CRM: Leads and Properties, each a list and a form, with Priya over
/// every screen once a call is up.
class CrmHome extends StatefulWidget {
  const CrmHome({super.key});

  @override
  State<CrmHome> createState() => _CrmHomeState();
}

/// How long after a call ends the app offers to log it.
const _logWithin = Duration(minutes: 30);

class _CrmHomeState extends State<CrmHome> with WidgetsBindingObserver {
  final crm = Crm();
  final phone = Phone();
  late final voice = Voice(crm, phone);

  /// The call the card offers to log, and the last one offered, so a
  /// dismissed card stays dismissed.
  PhoneCall? _offer;
  DateTime? _offered;

  // Priya's face is built while no call is up, so it is on screen as soon
  // as the next call is, rather than a second into her greeting. A call
  // takes the built face; when it ends, the next one is built.
  @override
  void initState() {
    super.initState();
    VoqalizeAvatar.preload(character);
    voice.addListener(_preloadBetweenCalls);
    WidgetsBinding.instance.addObserver(this);
    // Asked once the first frame is up, so the prompt has a screen under it.
    WidgetsBinding.instance.addPostFrameCallback((_) async {
      await phone.allow();
      await _checkCalls();
    });
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) unawaited(_checkCalls());
  }

  /// Back from the dialler: Priya hears the new calls, and a call that just
  /// ended, with a lead or long enough to matter, is offered for logging.
  Future<void> _checkCalls() async {
    unawaited(voice.sendCalls());
    final calls = await phone.recent(days: 1, limit: 5);
    final last = calls.where((c) => c.spoken).firstOrNull;
    if (!mounted || last == null || last.at == _offered) return;
    final recent = DateTime.now().difference(last.at.add(Duration(seconds: last.seconds))) < _logWithin;
    final worth = crm.leadWithPhone(last.mobileDigits) != null || last.seconds >= 30;
    if (recent && worth) setState(() => _offer = last);
  }

  void _dismissOffer() => setState(() {
    _offered = _offer?.at;
    _offer = null;
  });

  /// Opens the caller's lead, or a new one with their name and number, then
  /// brings Priya in to hear how it went.
  Future<void> _logOffer() async {
    final call = _offer;
    if (call == null) return;
    if ((crm.form?.dirty ?? false) && !await _discardOk()) return;
    _dismissOffer();
    final lead = crm.leadWithPhone(call.mobileDigits);
    if (lead != null) {
      crm.open(Kind.lead, lead, By.hand);
    } else {
      crm.startNew(Kind.lead, By.hand, {'name': call.name, 'phone': call.mobileDigits});
    }
    await voice.logCall(call);
  }

  bool _wasLive = false;

  // Only as a call ends: the listener fires on every state change.
  void _preloadBetweenCalls() {
    if (_wasLive && !voice.live) VoqalizeAvatar.preload(character);
    _wasLive = voice.live;
  }

  /// Leaves the open form, asking first if that would lose unsaved changes.
  Future<void> _leaveForm() async {
    final form = crm.form;
    if (form == null) return;
    if (form.dirty && !await _discardOk()) return;
    crm.back();
  }

  Future<bool> _discardOk() async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Discard changes?'),
        content: const Text('This form has changes that are not saved.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context, false), child: const Text('Keep editing')),
          TextButton(onPressed: () => Navigator.pop(context, true), child: const Text('Discard')),
        ],
      ),
    );
    return ok ?? false;
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    voice.removeListener(_preloadBetweenCalls);
    VoqalizeAvatar.unload(character);
    voice.dispose();
    crm.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: Listenable.merge([crm, voice]),
      builder: (context, _) {
        final kind = kindOn(crm.screen);
        final form = crm.form;
        return PopScope(
          canPop: form == null,
          onPopInvokedWithResult: (didPop, _) {
            if (!didPop) _leaveForm();
          },
          child: Scaffold(
            appBar: form == null ? _listBar(kind) : _formBar(form),
            body: Stack(
              children: [
                Positioned.fill(
                  child: form == null
                      ? RecordList(key: ValueKey(kind), crm: crm, kind: kind)
                      : RecordForm(crm: crm, form: form),
                ),
                if (_offer case final call?)
                  Positioned(
                    left: 12,
                    right: 12,
                    top: 8,
                    child: _LogCard(call: call, who: _callerName(call), onLog: _logOffer, onDismiss: _dismissOffer),
                  ),
                // One face for the whole app, above every screen, so changing
                // screen never remounts it.
                Positioned(right: 12, bottom: 12, child: _Priya(voice: voice)),
              ],
            ),
            bottomNavigationBar: NavigationBar(
              selectedIndex: kind == Kind.lead ? 0 : 1,
              onDestinationSelected: (i) async {
                if (crm.form?.dirty ?? false) {
                  if (!await _discardOk()) return;
                }
                crm.goTo(i == 0 ? Kind.lead : Kind.property, By.hand);
              },
              destinations: const [
                NavigationDestination(
                  icon: Icon(Icons.people_outline),
                  selectedIcon: Icon(Icons.people),
                  label: 'Leads',
                ),
                NavigationDestination(
                  icon: Icon(Icons.apartment_outlined),
                  selectedIcon: Icon(Icons.apartment),
                  label: 'Properties',
                ),
              ],
            ),
          ),
        );
      },
    );
  }

  String _callerName(PhoneCall call) {
    final lead = crm.leadWithPhone(call.mobileDigits);
    if (lead != null) return title(Kind.lead, crm.leads[lead]!);
    return call.name ?? call.mobileDigits;
  }

  PreferredSizeWidget _listBar(Kind kind) => AppBar(
    title: Text(kind == Kind.lead ? 'Leads' : 'Properties'),
    actions: [
      IconButton(
        tooltip: kind == Kind.lead ? 'New lead' : 'New property',
        icon: const Icon(Icons.add),
        onPressed: () => crm.startNew(kind, By.hand),
      ),
    ],
  );

  PreferredSizeWidget _formBar(OpenForm form) {
    final isNew = form.id == null;
    final name = form.kind == Kind.lead ? 'lead' : 'property';
    return AppBar(
      leading: BackButton(onPressed: _leaveForm),
      title: Text(isNew ? 'New $name' : title(form.kind, crm.records(form.kind)[form.id] ?? form.values)),
      actions: [
        if (!isNew)
          Padding(
            padding: const EdgeInsets.only(right: 4),
            child: Center(child: Text(form.id!, style: Theme.of(context).textTheme.labelMedium)),
          ),
        TextButton.icon(onPressed: crm.save, icon: const Icon(Icons.check), label: const Text('Save')),
      ],
    );
  }
}

/// Priya: a button to call her, then her face, what she is saying, and the
/// call's controls.
class _Priya extends StatelessWidget {
  const _Priya({required this.voice});
  final Voice voice;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    if (!voice.live) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.end,
        mainAxisSize: MainAxisSize.min,
        children: [
          if (voice.problem != null)
            ConstrainedBox(
              constraints: BoxConstraints(maxWidth: MediaQuery.sizeOf(context).width - 24),
              child: Card(
                color: scheme.errorContainer,
                child: Padding(
                  padding: const EdgeInsets.only(left: 12),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Flexible(
                        child: Text(voice.problem!, style: TextStyle(color: scheme.onErrorContainer)),
                      ),
                      IconButton(
                        tooltip: 'Dismiss',
                        icon: Icon(Icons.close, color: scheme.onErrorContainer),
                        onPressed: voice.dismissProblem,
                      ),
                    ],
                  ),
                ),
              ),
            ),
          FloatingActionButton.extended(
            onPressed: voice.starting ? null : voice.start,
            icon: voice.starting
                ? const SizedBox.square(dimension: 20, child: CircularProgressIndicator(strokeWidth: 2))
                : const Icon(Icons.mic),
            label: Text(voice.starting ? 'Connecting…' : 'Ask Priya'),
          ),
        ],
      );
    }
    // No transcript on screen: only what the call is doing, while that is news.
    final caption = voice.status;
    return Row(
      crossAxisAlignment: CrossAxisAlignment.end,
      mainAxisSize: MainAxisSize.min,
      children: [
        if (caption.isNotEmpty)
          ConstrainedBox(
            constraints: BoxConstraints(maxWidth: MediaQuery.sizeOf(context).width - 160),
            child: Card(
              margin: const EdgeInsets.only(right: 8, bottom: 8),
              child: Padding(
                padding: const EdgeInsets.all(10),
                child: Text(caption, maxLines: 4, overflow: TextOverflow.ellipsis),
              ),
            ),
          ),
        Material(
          elevation: 6,
          borderRadius: BorderRadius.circular(16),
          clipBehavior: Clip.antiAlias,
          child: Container(
            width: 120,
            // Always a decoration, only its colour changing: adding or
            // dropping one would remount the face beneath it.
            foregroundDecoration: BoxDecoration(
              border: Border.all(color: voice.speaking ? scheme.primary : Colors.transparent, width: 3),
              borderRadius: BorderRadius.circular(16),
            ),
            color: scheme.surfaceContainerHighest,
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                SizedBox(
                  height: 150,
                  child: VoqalizeAvatar(image: _clear, client: voice.client, character: character),
                ),
                Row(
                  mainAxisAlignment: MainAxisAlignment.spaceEvenly,
                  children: [
                    IconButton(
                      tooltip: voice.micOn ? 'Mute' : 'Unmute',
                      icon: Icon(voice.micOn ? Icons.mic : Icons.mic_off),
                      onPressed: voice.toggleMic,
                    ),
                    IconButton(
                      tooltip: 'End call',
                      icon: Icon(Icons.call_end, color: scheme.error),
                      onPressed: voice.stop,
                    ),
                  ],
                ),
              ],
            ),
          ),
        ),
      ],
    );
  }
}

/// "Just spoke to Pooja Sharma, 4 min. Log it with Priya?"
class _LogCard extends StatelessWidget {
  const _LogCard({required this.call, required this.who, required this.onLog, required this.onDismiss});
  final PhoneCall call;
  final String who;
  final VoidCallback onLog;
  final VoidCallback onDismiss;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Card(
      color: scheme.secondaryContainer,
      elevation: 4,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 8, 4, 8),
        child: Row(
          children: [
            Icon(
              call.direction == 'outgoing' ? Icons.call_made : Icons.call_received,
              color: scheme.onSecondaryContainer,
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Text(
                'Just spoke to $who, ${call.duration}.',
                style: TextStyle(color: scheme.onSecondaryContainer),
              ),
            ),
            FilledButton.tonalIcon(onPressed: onLog, icon: const Icon(Icons.mic), label: const Text('Log it')),
            IconButton(tooltip: 'Not now', icon: const Icon(Icons.close), onPressed: onDismiss),
          ],
        ),
      ),
    );
  }
}
