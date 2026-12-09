import 'dart:async';

import 'package:flutter/foundation.dart';

import 'records.dart';
import 'seed.dart';

/// The screens, by the names the brain knows them (CONTRACT.md).
enum Screen { leads, lead, properties, property }

Screen listOf(Kind kind) => kind == Kind.lead ? Screen.leads : Screen.properties;
Screen formOf(Kind kind) => kind == Kind.lead ? Screen.lead : Screen.property;
Kind kindOn(Screen s) => s == Screen.leads || s == Screen.lead ? Kind.lead : Kind.property;

/// What one list shows: the brain's chosen ids under a chip, or everything,
/// narrowed by what the person typed.
class ListFilter {
  List<String>? ids;
  String? label;
  String search = '';
}

/// The form on screen: one record, new or saved.
class OpenForm {
  OpenForm(this.kind, this.id, this.values);

  final Kind kind;

  /// Null until the record is saved.
  String? id;
  final CrmRecord values;

  /// Bumped for a field each time the voice sets it, so its text box takes
  /// the new value; a person's own typing leaves it alone.
  final revisions = <String, int>{};

  /// The fields the voice just set, shown highlighted for a moment.
  final flashed = <String>{};

  /// What stopped the last save, until the form changes.
  List<String> missing = const [];

  /// Changed since it opened or last saved, by either side.
  bool dirty = false;
}

/// Who made a change. Only a person's changes are reported to the brain: it
/// already knows what it did itself.
enum By { hand, voice }

/// The CRM: its records, what is on screen, and the open form. The app owns
/// the records; the brain is told about them and about what a person does.
class Crm extends ChangeNotifier {
  Crm() {
    for (final r in seedLeads()) {
      leads['${r['id']}'] = r;
    }
    for (final r in seedProperties()) {
      properties['${r['id']}'] = r;
    }
  }

  final leads = <String, CrmRecord>{};
  final properties = <String, CrmRecord>{};
  final lists = {Kind.lead: ListFilter(), Kind.property: ListFilter()};

  Screen screen = Screen.leads;
  OpenForm? form;

  /// Set by the call while one is up: sends the brain one `ui-event`.
  void Function(String event, Map<String, Object?> payload)? report;

  /// Where the app stands, for a brain that has just connected or reconnected
  /// (CONTRACT.md, `screen_synced`): the screen, the open form as it stands,
  /// and the chip on each list.
  Map<String, Object?> snapshot() {
    _flushEdits();
    final f = form;
    return {
      'screen': screen.name,
      'record_id': f?.id,
      'values': f == null ? null : Map.of(f.values),
      'dirty': f?.dirty ?? false,
      'shown': {
        for (final MapEntry(:key, :value) in lists.entries)
          key.name: value.ids == null ? null : {'label': value.label, 'ids': value.ids},
      },
    };
  }

  final _searchTimers = <Kind, Timer>{};
  final _pending = <String, ({Timer timer, void Function() tell})>{};
  Timer? _flashTimer;

  Map<String, CrmRecord> records(Kind kind) => kind == Kind.lead ? leads : properties;

  void _tell(By by, String event, Map<String, Object?> payload) {
    if (by == By.hand) report?.call(event, payload);
  }

  /// The rows a list shows now.
  List<CrmRecord> rows(Kind kind) {
    final view = lists[kind]!;
    final all = records(kind);
    final base = view.ids == null ? all.values.toList().reversed.toList() : [for (final id in view.ids!) ?all[id]];
    return [
      for (final r in base)
        if (matchesText(kind, r, view.search)) r,
    ];
  }

  // ---- Lists ----

  /// Shows a list with its filter cleared.
  void goTo(Kind kind, By by) {
    _flushEdits();
    final view = lists[kind]!
      ..ids = null
      ..label = null;
    view.search = '';
    screen = listOf(kind);
    form = null;
    notifyListeners();
    _tell(by, 'screen_shown', {'screen': screen.name, 'record_id': null});
  }

  /// Shows a list with only [ids], in order, under [label].
  void show(Kind kind, List<String> ids, String label) {
    _flushEdits();
    lists[kind]!
      ..ids = ids
      ..label = label
      ..search = '';
    screen = listOf(kind);
    form = null;
    notifyListeners();
  }

  /// The person removed the brain's chip.
  void clearChip(Kind kind) {
    lists[kind]!
      ..ids = null
      ..label = null;
    notifyListeners();
    _tell(By.hand, 'list_searched', {'kind': kind.name, 'text': lists[kind]!.search});
  }

  /// The person typed in a list's search box. The brain hears once they pause.
  void search(Kind kind, String text) {
    lists[kind]!.search = text;
    notifyListeners();
    _searchTimers[kind]?.cancel();
    _searchTimers[kind] = Timer(const Duration(milliseconds: 700), () {
      _tell(By.hand, 'list_searched', {'kind': kind.name, 'text': text});
    });
  }

  // ---- Forms ----

  void open(Kind kind, String id, By by) {
    _flushEdits();
    final record = records(kind)[id];
    if (record == null) return;
    form = OpenForm(kind, id, Map.of(record));
    screen = formOf(kind);
    notifyListeners();
    _tell(by, 'screen_shown', {'screen': screen.name, 'record_id': id});
  }

  void startNew(Kind kind, By by, [Map<String, Object?> values = const {}]) {
    _flushEdits();
    final defaults = kind == Kind.lead ? {'status': 'new'} : {'status': 'available'};
    form = OpenForm(kind, null, {...defaults});
    screen = formOf(kind);
    _apply(values, flash: by == By.voice);
    notifyListeners();
    _tell(by, 'screen_shown', {'screen': screen.name, 'record_id': null});
  }

  /// The voice set fields on the open form. With none of that kind open, it
  /// starts one.
  void setFields(Kind kind, Map<String, Object?> values) {
    if (form?.kind != kind) {
      startNew(kind, By.voice, values);
      return;
    }
    _apply(values, flash: true);
    notifyListeners();
  }

  void _apply(Map<String, Object?> values, {required bool flash}) {
    final f = form!;
    for (final MapEntry(:key, :value) in values.entries) {
      final spec = fieldNamed(f.kind, key);
      if (spec == null) continue;
      // The voice wins over a typed edit still waiting to be reported: the
      // brain set this value itself, so a late report of the old one would
      // leave its mirror holding what the screen no longer shows.
      _pending.remove(key)?.timer.cancel();
      final v = normalise(spec, value);
      if (v == null) {
        f.values.remove(key);
      } else {
        f.values[key] = v;
      }
      f.revisions[key] = (f.revisions[key] ?? 0) + 1;
      if (flash) f.flashed.add(key);
      f.dirty = true;
    }
    f.missing = const [];
    if (flash) {
      _flashTimer?.cancel();
      _flashTimer = Timer(const Duration(milliseconds: 1600), () {
        form?.flashed.clear();
        notifyListeners();
      });
    }
  }

  /// The person changed a field by hand.
  void edit(String name, Object? value) {
    final f = form;
    if (f == null) return;
    final spec = fieldNamed(f.kind, name)!;
    final v = normalise(spec, value);
    if (v == null) {
      f.values.remove(name);
    } else {
      f.values[name] = v;
    }
    f.missing = const [];
    f.dirty = true;
    notifyListeners();
    // A typed field is reported once the typing pauses, not per keystroke.
    _pending[name]?.timer.cancel();
    void tell() {
      _pending.remove(name);
      _tell(By.hand, 'field_edited', {'kind': f.kind.name, 'field': name, 'value': v});
    }

    if (_typed.contains(spec.type)) {
      _pending[name] = (timer: Timer(const Duration(milliseconds: 900), tell), tell: tell);
    } else {
      tell();
    }
  }

  static const _typed = {
    FieldType.text,
    FieldType.phone,
    FieldType.email,
    FieldType.longText,
    FieldType.rupees,
    FieldType.number,
  };

  /// Sends any typed edit still waiting, so the brain hears it before the
  /// form saves or closes.
  void _flushEdits() {
    for (final p in [..._pending.values]) {
      p.timer.cancel();
      p.tell();
    }
  }

  /// Saves the open form. The brain hears the outcome whoever pressed Save,
  /// since only the app knows the id it gave the record.
  void save() {
    final f = form;
    if (f == null) return;
    _flushEdits();
    final missing = problems(f.kind, f.values);
    if (missing.isNotEmpty) {
      f.missing = missing;
      notifyListeners();
      report?.call('save_refused', {'kind': f.kind.name, 'missing': missing});
      return;
    }
    final id = f.id ?? _nextId(f.kind);
    final record = <String, Object?>{...f.values, 'id': id};
    records(f.kind)[id] = record;
    f.id = id;
    f.missing = const [];
    f.dirty = false;
    notifyListeners();
    report?.call('record_saved', {'kind': f.kind.name, 'record': record});
  }

  /// The voice changed a saved record without opening it: sets [values],
  /// saves, and tells the brain the record as it now stands. An open form on
  /// that record shows the change too.
  void update(Kind kind, String id, Map<String, Object?> values) {
    final record = records(kind)[id];
    if (record == null) return;
    final next = <String, Object?>{...record};
    for (final MapEntry(:key, :value) in values.entries) {
      final spec = fieldNamed(kind, key);
      if (spec == null) continue;
      final v = normalise(spec, value);
      if (v == null) {
        next.remove(key);
      } else {
        next[key] = v;
      }
    }
    records(kind)[id] = next;
    final f = form;
    if (f != null && f.kind == kind && f.id == id) {
      final wasDirty = f.dirty;
      _apply(values, flash: true);
      f.dirty = wasDirty;
    }
    notifyListeners();
    report?.call('record_updated', {'kind': kind.name, 'record': next});
  }

  /// The lead whose mobile is [digits], if any.
  String? leadWithPhone(String digits) {
    if (digits.length < 10) return null;
    for (final MapEntry(:key, :value) in leads.entries) {
      if (mobile('${value['phone'] ?? ''}') == digits) return key;
    }
    return null;
  }

  /// Back from a form to its list, by hand.
  void back() {
    final f = form;
    if (f == null) return;
    _flushEdits();
    screen = listOf(f.kind);
    form = null;
    notifyListeners();
    _tell(By.hand, 'screen_shown', {'screen': screen.name, 'record_id': null});
  }

  String _nextId(Kind kind) {
    var top = kind == Kind.lead ? 1000 : 2000;
    for (final id in records(kind).keys) {
      final n = int.tryParse(id.split('-').last) ?? 0;
      if (n > top) top = n;
    }
    return '${kind.prefix}-${top + 1}';
  }

  @override
  void dispose() {
    for (final t in _searchTimers.values) {
      t.cancel();
    }
    _flashTimer?.cancel();
    for (final p in _pending.values) {
      p.timer.cancel();
    }
    super.dispose();
  }
}
