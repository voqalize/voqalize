// The CRM's record kinds, their fields and the rules for saving one.
//
// The brain holds the same rules in `demos/realty_crm/backend/records.py` in
// the voqalize repository, and `demos/realty_crm/CONTRACT.md` there is the
// contract between the two: field names, wire values and the save rules. A
// change to a field or a rule goes in both places.

/// A record is its wire form: field name to wire value, plus `id`.
typedef CrmRecord = Map<String, Object?>;

enum Kind {
  lead,
  property;

  /// The id prefix this app gives a new record.
  String get prefix => this == lead ? 'L' : 'P';
}

Kind kindOf(String wire) => Kind.values.byName(wire);

enum FieldType { text, phone, email, longText, rupees, number, choice, multi, flag, date }

/// One field of a form.
class FieldSpec {
  const FieldSpec(this.name, this.label, this.type, {this.choices = const [], this.hint});

  final String name;
  final String label;
  final FieldType type;

  /// Wire values, in the order the form offers them.
  final List<String> choices;
  final String? hint;
}

/// How the app shows a wire value. A value missing here shows as itself with
/// its first letter raised.
const labels = <String, String>{
  'buy': 'Buy',
  'rent': 'Rent',
  'sale': 'Sale',
  'apartment': 'Apartment',
  'villa': 'Villa',
  'independent_house': 'Independent house',
  'plot': 'Plot',
  'commercial': 'Commercial',
  '1rk': '1 RK',
  '1bhk': '1 BHK',
  '2bhk': '2 BHK',
  '3bhk': '3 BHK',
  '4bhk': '4 BHK',
  '5bhk_plus': '5+ BHK',
  'delhi_ncr': 'Delhi NCR',
  '99acres': '99acres',
  'magicbricks': 'MagicBricks',
  'housing': 'Housing.com',
  'walk_in': 'Walk-in',
  'google_ads': 'Google Ads',
  'channel_partner': 'Channel partner',
  'site_visit_scheduled': 'Site visit scheduled',
  'site_visit_done': 'Site visit done',
  'under_construction': 'Under construction',
  'self_use': 'Self use',
  'semi_furnished': 'Semi-furnished',
  'fully_furnished': 'Fully furnished',
  'on_hold': 'On hold',
  'north_east': 'North-east',
  'north_west': 'North-west',
  'south_east': 'South-east',
  'south_west': 'South-west',
  'power_backup': 'Power backup',
  'covered_parking': 'Covered parking',
  'swimming_pool': 'Swimming pool',
  'play_area': 'Play area',
};

String label(Object? value) {
  final text = '$value';
  final known = labels[text];
  if (known != null) return known;
  final words = text.replaceAll('_', ' ');
  return words.isEmpty ? words : words[0].toUpperCase() + words.substring(1);
}

const _propertyTypes = ['apartment', 'villa', 'independent_house', 'plot', 'commercial'];
const _bhk = ['1rk', '1bhk', '2bhk', '3bhk', '4bhk', '5bhk_plus'];
const _cities = ['bengaluru', 'mumbai', 'pune', 'hyderabad', 'chennai', 'delhi_ncr', 'kolkata', 'ahmedabad'];

/// The lead form's fields, in the order it shows them.
const leadFields = <FieldSpec>[
  FieldSpec('name', 'Name', FieldType.text),
  FieldSpec('phone', 'Mobile', FieldType.phone, hint: '10 digits'),
  FieldSpec('email', 'Email', FieldType.email),
  FieldSpec(
    'source',
    'Source',
    FieldType.choice,
    choices: [
      'website',
      '99acres',
      'magicbricks',
      'housing',
      'walk_in',
      'referral',
      'facebook',
      'google_ads',
      'channel_partner',
    ],
  ),
  FieldSpec(
    'status',
    'Status',
    FieldType.choice,
    choices: ['new', 'contacted', 'site_visit_scheduled', 'site_visit_done', 'negotiation', 'booked', 'lost'],
  ),
  FieldSpec('deal', 'Looking to', FieldType.choice, choices: ['buy', 'rent']),
  FieldSpec('property_type', 'Property type', FieldType.choice, choices: _propertyTypes),
  FieldSpec('bhk', 'Configuration', FieldType.choice, choices: _bhk),
  FieldSpec('city', 'City', FieldType.choice, choices: _cities),
  FieldSpec('localities', 'Preferred localities', FieldType.text, hint: 'Comma separated'),
  FieldSpec('budget_min', 'Budget from', FieldType.rupees),
  FieldSpec('budget_max', 'Budget up to', FieldType.rupees),
  FieldSpec('possession', 'Possession', FieldType.choice, choices: ['ready', 'under_construction', 'any']),
  FieldSpec('purpose', 'Purpose', FieldType.choice, choices: ['self_use', 'investment']),
  FieldSpec('home_loan', 'Needs a home loan', FieldType.flag),
  FieldSpec('follow_up', 'Follow up on', FieldType.date),
  FieldSpec('notes', 'Notes', FieldType.longText),
];

/// The property form's fields, in the order it shows them.
const propertyFields = <FieldSpec>[
  FieldSpec('listing', 'Listed for', FieldType.choice, choices: ['sale', 'rent']),
  FieldSpec('property_type', 'Property type', FieldType.choice, choices: _propertyTypes),
  FieldSpec('bhk', 'Configuration', FieldType.choice, choices: _bhk),
  FieldSpec('project', 'Project / building', FieldType.text),
  FieldSpec('city', 'City', FieldType.choice, choices: _cities),
  FieldSpec('locality', 'Locality', FieldType.text),
  FieldSpec('carpet_area', 'Carpet area (sq ft)', FieldType.number),
  FieldSpec('floor', 'Floor', FieldType.number),
  FieldSpec('total_floors', 'Total floors', FieldType.number),
  FieldSpec(
    'facing',
    'Facing',
    FieldType.choice,
    choices: ['east', 'west', 'north', 'south', 'north_east', 'north_west', 'south_east', 'south_west'],
  ),
  FieldSpec(
    'furnishing',
    'Furnishing',
    FieldType.choice,
    choices: ['unfurnished', 'semi_furnished', 'fully_furnished'],
  ),
  FieldSpec('price', 'Asking price', FieldType.rupees),
  FieldSpec('rent', 'Monthly rent', FieldType.rupees),
  FieldSpec('deposit', 'Deposit', FieldType.rupees),
  FieldSpec('possession', 'Possession', FieldType.choice, choices: ['ready', 'under_construction']),
  FieldSpec('rera', 'RERA number', FieldType.text),
  FieldSpec(
    'amenities',
    'Amenities',
    FieldType.multi,
    choices: [
      'lift',
      'power_backup',
      'covered_parking',
      'gym',
      'swimming_pool',
      'clubhouse',
      'security',
      'play_area',
      'garden',
    ],
  ),
  FieldSpec('owner_name', 'Owner name', FieldType.text),
  FieldSpec('owner_phone', 'Owner mobile', FieldType.phone, hint: '10 digits'),
  FieldSpec('status', 'Status', FieldType.choice, choices: ['available', 'on_hold', 'sold', 'rented']),
];

List<FieldSpec> fieldsOf(Kind kind) => kind == Kind.lead ? leadFields : propertyFields;

FieldSpec? fieldNamed(Kind kind, String name) {
  for (final f in fieldsOf(kind)) {
    if (f.name == name) return f;
  }
  return null;
}

/// A value as the record holds it: the wire form, or null for empty.
Object? normalise(FieldSpec field, Object? value) {
  if (value == null) return null;
  switch (field.type) {
    case FieldType.rupees || FieldType.number:
      if (value is num) return value.round();
      final digits = '$value'.replaceAll(RegExp(r'[^\d]'), '');
      return digits.isEmpty ? null : int.parse(digits);
    case FieldType.phone:
      final digits = mobile('$value');
      return digits.isEmpty ? null : digits;
    case FieldType.flag:
      return value == true || value == 'true';
    case FieldType.multi:
      return value is List ? [for (final v in value) '$v'] : ['$value'];
    default:
      final text = '$value';
      return text.trim().isEmpty ? null : text;
  }
}

/// The ten digits of an Indian mobile number, without +91, spaces or dashes.
String mobile(String text) {
  var digits = text.replaceAll(RegExp(r'\D'), '');
  if (digits.length == 12 && digits.startsWith('91')) digits = digits.substring(2);
  if (digits.length == 11 && digits.startsWith('0')) digits = digits.substring(1);
  return digits;
}

final _mobile = RegExp(r'^[6-9]\d{9}$');

bool _set(Object? v) => v != null && v != '' && v != false && !(v is List && v.isEmpty);

/// What stops this form saving, in the brain's words; empty when it saves.
List<String> problems(Kind kind, CrmRecord values) {
  final out = <String>[];
  if (kind == Kind.lead) {
    if ('${values['name'] ?? ''}'.trim().isEmpty) out.add("the lead's name");
    final phone = values['phone'];
    if (!_set(phone)) {
      out.add('a mobile number');
    } else if (!_mobile.hasMatch(mobile('$phone'))) {
      out.add('a valid ten-digit mobile number');
    }
    final low = values['budget_min'], high = values['budget_max'];
    if (low is int && high is int && low > 0 && high > 0 && low > high) {
      out.add('a minimum budget below the maximum');
    }
    return out;
  }
  for (final (name, said) in [
    ('listing', 'whether it is for sale or rent'),
    ('property_type', 'the property type'),
    ('city', 'the city'),
    ('locality', 'the locality'),
  ]) {
    if (!_set(values[name])) out.add(said);
  }
  if (values['listing'] == 'sale' && !_set(values['price'])) out.add('the asking price');
  if (values['listing'] == 'rent' && !_set(values['rent'])) out.add('the monthly rent');
  final owner = values['owner_phone'];
  if (_set(owner) && !_mobile.hasMatch(mobile('$owner'))) out.add('a valid ten-digit owner mobile number');
  return out;
}

/// ₹ in the Indian way: lakh and crore.
String rupees(Object? amount) {
  if (amount is! num || amount == 0) return '';
  String short(double v) {
    var s = v.toStringAsFixed(2);
    s = s.replaceFirst(RegExp(r'0+$'), '').replaceFirst(RegExp(r'\.$'), '');
    return s;
  }

  if (amount >= 10000000) return '₹${short(amount / 10000000)} crore';
  if (amount >= 100000) return '₹${short(amount / 100000)} lakh';
  return '₹${_indianGroups(amount.round())}';
}

String _indianGroups(int n) {
  final s = '$n';
  if (s.length <= 3) return s;
  final last = s.substring(s.length - 3);
  var rest = s.substring(0, s.length - 3);
  final groups = <String>[];
  while (rest.length > 2) {
    groups.insert(0, rest.substring(rest.length - 2));
    rest = rest.substring(0, rest.length - 2);
  }
  if (rest.isNotEmpty) groups.insert(0, rest);
  return '${groups.join(',')},$last';
}

/// A list row's first line.
String title(Kind kind, CrmRecord r) {
  if (kind == Kind.lead) return '${r['name'] ?? 'Unnamed lead'}';
  final parts = [if (r['bhk'] != null) label(r['bhk']), label(r['property_type'] ?? 'property')];
  final where = r['project'] ?? r['locality'];
  return parts.join(' ') + (where == null ? '' : ' · $where');
}

/// A list row's second line.
String subtitle(Kind kind, CrmRecord r) {
  final bits = <String>[];
  if (kind == Kind.lead) {
    final want = [
      for (final k in ['deal', 'bhk', 'property_type'])
        if (r[k] != null) label(r[k]),
    ];
    if (want.isNotEmpty) bits.add(want.join(' '));
    final where = r['localities'] ?? (r['city'] == null ? null : label(r['city']));
    if (where != null) bits.add('$where');
    final low = r['budget_min'], high = r['budget_max'];
    if (high != null) bits.add(low == null ? 'up to ${rupees(high)}' : '${rupees(low)}–${rupees(high)}');
    return bits.join(' · ');
  }
  if (r['listing'] == 'rent' && r['rent'] != null) {
    bits.add('${rupees(r['rent'])}/month');
  } else if (r['price'] != null) {
    bits.add(rupees(r['price']));
  }
  if (r['carpet_area'] != null) bits.add('${r['carpet_area']} sq ft');
  final where = [if (r['project'] != null) r['locality'], if (r['city'] != null) label(r['city'])];
  if (where.isNotEmpty) bits.add(where.whereType<Object>().join(', '));
  return bits.join(' · ');
}

/// Whether every word of [text] is in one of the record's text fields, as a
/// person typing in the list's search box expects.
bool matchesText(Kind kind, CrmRecord r, String text) {
  if (text.trim().isEmpty) return true;
  final fields = kind == Kind.lead
      ? ['name', 'phone', 'email', 'localities', 'notes']
      : ['project', 'locality', 'owner_name', 'owner_phone', 'rera'];
  final hay = [
    for (final f in fields) '${r[f] ?? ''}',
    label(r['city'] ?? ''),
    label(r['bhk'] ?? ''),
  ].join(' ').toLowerCase();
  return text.toLowerCase().split(RegExp(r'\s+')).where((w) => w.isNotEmpty).every(hay.contains);
}
