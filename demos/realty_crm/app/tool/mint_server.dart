// A development stand-in for the backend that mints the app's sessions.
//
// A phone app holds no Voqalize key: anything shipped in an APK can be read out
// of it. Your backend keeps the secret key and asks `sessions.connect` for a
// session per call; the app POSTs here and connects with what comes back.
//
//   VOQALIZE_SECRET_KEY=sk_... VOQALIZE_AGENT_ID=<agent id> \
//     dart run tool/mint_server.dart
//
// VOQALIZE_API defaults to Voqalize's sessions.connect. PORT defaults to 8787, which the
// Android emulator reaches as 10.0.2.2:8787 (the app's default MINT_URL). For a
// phone on your network set HOST=0.0.0.0 and build with MINT_URL pointing here.
import 'dart:convert';
import 'dart:io';

Future<void> main() async {
  final env = Platform.environment;
  final key = env['VOQALIZE_SECRET_KEY'];
  final agent = env['VOQALIZE_AGENT_ID'];
  if (key == null || agent == null) {
    stderr.writeln('Set VOQALIZE_SECRET_KEY and VOQALIZE_AGENT_ID.');
    exit(64);
  }
  final api = Uri.parse(env['VOQALIZE_API'] ?? 'https://signal.voqalize.com/api/v1/sessions.connect');
  final server = await HttpServer.bind(env['HOST'] ?? InternetAddress.loopbackIPv4, int.parse(env['PORT'] ?? '8787'));
  stdout.writeln('Minting sessions for ${server.address.address}:${server.port}/session via ${api.host}');

  final http = HttpClient();
  await for (final request in server) {
    if (request.method != 'POST' || request.uri.path != '/session') {
      request.response
        ..statusCode = HttpStatus.notFound
        ..close();
      continue;
    }
    try {
      final upstream = await http.postUrl(api)
        ..headers.set(HttpHeaders.authorizationHeader, 'Bearer $key')
        ..headers.contentType = ContentType.json
        ..write(jsonEncode({'agent_id': agent}));
      final answer = await upstream.close();
      final body = await answer.transform(utf8.decoder).join();
      stdout.writeln('session ${answer.statusCode}');
      request.response
        ..statusCode = answer.statusCode
        ..headers.contentType = ContentType.json
        ..write(body);
    } catch (e) {
      stderr.writeln('mint failed: $e');
      request.response.statusCode = HttpStatus.badGateway;
    }
    await request.response.close();
  }
}
