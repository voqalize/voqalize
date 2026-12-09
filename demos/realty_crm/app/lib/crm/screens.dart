import 'package:material_ui/material_ui.dart';

import 'records.dart';
import 'state.dart';

const _statusColours = <String, Color>{
  'new': Color(0xFF1565C0),
  'contacted': Color(0xFF6A1B9A),
  'site_visit_scheduled': Color(0xFFEF6C00),
  'site_visit_done': Color(0xFF00838F),
  'negotiation': Color(0xFFAD1457),
  'booked': Color(0xFF2E7D32),
  'lost': Color(0xFF616161),
  'available': Color(0xFF2E7D32),
  'on_hold': Color(0xFFEF6C00),
  'sold': Color(0xFF616161),
  'rented': Color(0xFF616161),
};

class StatusPill extends StatelessWidget {
  const StatusPill(this.status, {super.key});
  final Object? status;

  @override
  Widget build(BuildContext context) {
    if (status == null) return const SizedBox.shrink();
    final colour = _statusColours['$status'] ?? Colors.blueGrey;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: BoxDecoration(color: colour.withValues(alpha: 0.12), borderRadius: BorderRadius.circular(12)),
      child: Text(
        label(status),
        style: TextStyle(color: colour, fontSize: 11, fontWeight: FontWeight.w600),
      ),
    );
  }
}

/// The Leads or Properties list: a search box, the brain's chip when it chose
/// the rows, and the rows.
class RecordList extends StatefulWidget {
  const RecordList({super.key, required this.crm, required this.kind});
  final Crm crm;
  final Kind kind;

  @override
  State<RecordList> createState() => _RecordListState();
}

class _RecordListState extends State<RecordList> {
  late final _search = TextEditingController(text: widget.crm.lists[widget.kind]!.search);

  @override
  void didUpdateWidget(RecordList old) {
    super.didUpdateWidget(old);
    final text = widget.crm.lists[widget.kind]!.search;
    if (_search.text != text) _search.text = text;
  }

  @override
  void dispose() {
    _search.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final crm = widget.crm;
    final kind = widget.kind;
    final view = crm.lists[kind]!;
    final rows = crm.rows(kind);
    final today = DateTime.now().toIso8601String().substring(0, 10);
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(12, 8, 12, 4),
          child: TextField(
            controller: _search,
            onChanged: (t) => crm.search(kind, t),
            decoration: InputDecoration(
              prefixIcon: const Icon(Icons.search),
              hintText: kind == Kind.lead ? 'Search name, mobile, locality' : 'Search project, locality, owner',
              isDense: true,
              filled: true,
              border: OutlineInputBorder(borderRadius: BorderRadius.circular(28), borderSide: BorderSide.none),
            ),
          ),
        ),
        if (view.label != null)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 12),
            child: Align(
              alignment: Alignment.centerLeft,
              child: InputChip(
                avatar: const Icon(Icons.record_voice_over, size: 16),
                label: Text(view.label!.isEmpty ? 'Priya\'s pick' : view.label!),
                onDeleted: () => crm.clearChip(kind),
              ),
            ),
          ),
        Expanded(
          child: rows.isEmpty
              ? const Center(child: Text('Nothing matches.'))
              : ListView.separated(
                  padding: const EdgeInsets.only(bottom: 180),
                  itemCount: rows.length,
                  separatorBuilder: (_, _) => const Divider(height: 1, indent: 72),
                  itemBuilder: (context, i) {
                    final r = rows[i];
                    final due =
                        kind == Kind.lead && r['follow_up'] != null && '${r['follow_up']}'.compareTo(today) <= 0;
                    return ListTile(
                      leading: kind == Kind.lead ? _initials('${r['name'] ?? '?'}') : _typeIcon(r['property_type']),
                      title: Text(title(kind, r), maxLines: 1, overflow: TextOverflow.ellipsis),
                      subtitle: Text(subtitle(kind, r), maxLines: 2, overflow: TextOverflow.ellipsis),
                      trailing: Column(
                        mainAxisAlignment: MainAxisAlignment.center,
                        crossAxisAlignment: CrossAxisAlignment.end,
                        children: [
                          StatusPill(r['status']),
                          if (kind == Kind.lead && r['follow_up'] != null)
                            Padding(
                              padding: const EdgeInsets.only(top: 4),
                              child: Text(
                                due ? 'Follow up due' : 'Follow up ${r['follow_up']}',
                                style: TextStyle(fontSize: 11, color: due ? Colors.red.shade700 : null),
                              ),
                            ),
                        ],
                      ),
                      onTap: () => crm.open(kind, '${r['id']}', By.hand),
                    );
                  },
                ),
        ),
      ],
    );
  }

  Widget _initials(String name) {
    final parts = name.trim().split(RegExp(r'\s+'));
    final text = parts.take(2).map((p) => p.isEmpty ? '' : p[0]).join().toUpperCase();
    return CircleAvatar(child: Text(text));
  }

  Widget _typeIcon(Object? type) => CircleAvatar(
    child: Icon(switch (type) {
      'villa' || 'independent_house' => Icons.house_outlined,
      'plot' => Icons.landscape_outlined,
      'commercial' => Icons.storefront_outlined,
      _ => Icons.apartment_outlined,
    }),
  );
}

/// The capture form for one lead or property.
class RecordForm extends StatelessWidget {
  const RecordForm({super.key, required this.crm, required this.form});
  final Crm crm;
  final OpenForm form;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 200),
      children: [
        if (form.missing.isNotEmpty)
          Card(
            color: scheme.errorContainer,
            child: Padding(
              padding: const EdgeInsets.all(12),
              child: Text(
                'Still needed to save: ${form.missing.join(', ')}.',
                style: TextStyle(color: scheme.onErrorContainer),
              ),
            ),
          ),
        for (final spec in fieldsOf(form.kind))
          if (_shows(spec))
            AnimatedContainer(
              duration: const Duration(milliseconds: 300),
              margin: const EdgeInsets.symmetric(vertical: 4),
              padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 4),
              decoration: BoxDecoration(
                color: form.flashed.contains(spec.name) ? scheme.primaryContainer : Colors.transparent,
                borderRadius: BorderRadius.circular(8),
              ),
              child: _field(context, spec),
            ),
      ],
    );
  }

  /// A rental has no price and a sale no rent or deposit.
  bool _shows(FieldSpec spec) {
    if (form.kind != Kind.property) return true;
    final listing = form.values['listing'];
    if (spec.name == 'price') return listing != 'rent';
    if (spec.name == 'rent' || spec.name == 'deposit') return listing != 'sale';
    return true;
  }

  Widget _field(BuildContext context, FieldSpec spec) {
    final value = form.values[spec.name];
    final key = ValueKey('${form.kind.name}-${form.id}-${spec.name}-${form.revisions[spec.name] ?? 0}');
    switch (spec.type) {
      case FieldType.choice:
        return _Labelled(
          spec.label,
          Wrap(
            spacing: 6,
            runSpacing: 2,
            children: [
              for (final c in spec.choices)
                ChoiceChip(
                  label: Text(label(c)),
                  selected: value == c,
                  visualDensity: VisualDensity.compact,
                  onSelected: (on) => crm.edit(spec.name, on ? c : null),
                ),
            ],
          ),
        );
      case FieldType.multi:
        final chosen = (value as List?)?.cast<String>() ?? const <String>[];
        return _Labelled(
          spec.label,
          Wrap(
            spacing: 6,
            runSpacing: 2,
            children: [
              for (final c in spec.choices)
                FilterChip(
                  label: Text(label(c)),
                  selected: chosen.contains(c),
                  visualDensity: VisualDensity.compact,
                  onSelected: (on) => crm.edit(
                    spec.name,
                    on
                        ? [...chosen, c]
                        : [
                            for (final x in chosen)
                              if (x != c) x,
                          ],
                  ),
                ),
            ],
          ),
        );
      case FieldType.flag:
        return SwitchListTile(
          contentPadding: EdgeInsets.zero,
          title: Text(spec.label),
          value: value == true,
          onChanged: (on) => crm.edit(spec.name, on),
        );
      case FieldType.date:
        return ListTile(
          contentPadding: EdgeInsets.zero,
          leading: const Icon(Icons.event),
          title: Text(spec.label),
          subtitle: Text(value == null ? 'Not set' : '$value'),
          trailing: value == null
              ? null
              : IconButton(icon: const Icon(Icons.clear), onPressed: () => crm.edit(spec.name, null)),
          onTap: () async {
            final now = DateTime.now();
            final picked = await showDatePicker(
              context: context,
              initialDate: DateTime.tryParse('${value ?? ''}') ?? now,
              firstDate: now.subtract(const Duration(days: 365)),
              lastDate: now.add(const Duration(days: 730)),
            );
            if (picked != null) crm.edit(spec.name, picked.toIso8601String().substring(0, 10));
          },
        );
      default:
        final money = spec.type == FieldType.rupees;
        return TextFormField(
          key: key,
          initialValue: value == null ? '' : '$value',
          maxLines: spec.type == FieldType.longText ? 4 : 1,
          keyboardType: switch (spec.type) {
            FieldType.phone => TextInputType.phone,
            FieldType.email => TextInputType.emailAddress,
            FieldType.rupees || FieldType.number => TextInputType.number,
            FieldType.longText => TextInputType.multiline,
            _ => TextInputType.text,
          },
          textCapitalization: spec.type == FieldType.text ? TextCapitalization.words : TextCapitalization.sentences,
          decoration: InputDecoration(
            labelText: spec.label,
            hintText: spec.hint,
            prefixText: money ? '₹ ' : (spec.type == FieldType.phone ? '+91 ' : null),
            helperText: money && value != null ? rupees(value) : null,
            border: const OutlineInputBorder(),
            isDense: true,
          ),
          onChanged: (t) => crm.edit(spec.name, t),
        );
    }
  }
}

class _Labelled extends StatelessWidget {
  const _Labelled(this.label, this.child);
  final String label;
  final Widget child;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      Padding(
        padding: const EdgeInsets.only(bottom: 4, top: 4),
        child: Text(label, style: Theme.of(context).textTheme.labelLarge),
      ),
      child,
    ],
  );
}
