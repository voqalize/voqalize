import 'package:flutter/services.dart';

import 'records.dart';

/// One call from the phone's log (CONTRACT.md, "The phone").
class PhoneCall {
  PhoneCall({
    required this.phone,
    required this.name,
    required this.direction,
    required this.at,
    required this.seconds,
  });

  factory PhoneCall.fromMap(Map<Object?, Object?> m) => PhoneCall(
    phone: '${m['phone']}',
    name: m['name'] as String?,
    direction: '${m['direction']}',
    at: DateTime.fromMillisecondsSinceEpoch((m['millis'] as num).toInt()),
    seconds: (m['seconds'] as num?)?.toInt() ?? 0,
  );

  final String phone;
  final String? name;

  /// incoming, outgoing, missed or rejected.
  final String direction;
  final DateTime at;
  final int seconds;

  bool get spoken => seconds > 0 && (direction == 'incoming' || direction == 'outgoing');

  /// The ten digits, for matching against a lead's mobile.
  String get mobileDigits => mobile(phone);

  String get duration => seconds < 60 ? '$seconds sec' : '${(seconds / 60).round()} min';

  Map<String, Object?> toWire() => {
    'phone': phone,
    'name': name,
    'direction': direction,
    // Local time, without a zone: the agent's own clock.
    'at': at.toIso8601String().split('.').first,
    'seconds': seconds,
  };
}

/// The phone's call log and contacts, through MainActivity's channel. Every
/// read is empty rather than an error when the agent has not allowed it, or
/// on a platform with no such channel.
class Phone {
  static const _channel = MethodChannel('crm/phone');

  bool? allowed;

  /// Asks for the call log and contacts once; after that, reports the answer.
  Future<bool> allow() async {
    try {
      allowed = await _channel.invokeMethod<bool>('allow') ?? false;
    } on Object {
      allowed = false;
    }
    return allowed!;
  }

  /// The last week's calls, newest first.
  Future<List<PhoneCall>> recent({int days = 7, int limit = 30}) async {
    try {
      allowed = await _channel.invokeMethod<bool>('allowed') ?? false;
      if (!allowed!) return const [];
      final rows = await _channel.invokeListMethod<Map<Object?, Object?>>('recentCalls', {
        'days': days,
        'limit': limit,
      });
      return [for (final r in rows ?? const <Map<Object?, Object?>>[]) PhoneCall.fromMap(r)];
    } on Object {
      return const [];
    }
  }
}
