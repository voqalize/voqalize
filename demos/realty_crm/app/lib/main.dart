import 'package:material_ui/material_ui.dart';

import 'crm/home.dart';

void main() => runApp(const ExampleApp());

/// A real-estate CRM run by voice: leads and properties, with Priya on every
/// screen.
class ExampleApp extends StatelessWidget {
  const ExampleApp({super.key});

  @override
  Widget build(BuildContext context) => MaterialApp(
    title: 'Realty CRM',
    theme: ThemeData(colorSchemeSeed: const Color(0xFF0B6E4F)),
    home: const CrmHome(),
  );
}
