package kit

// LatamSpanish is Latin American Spanish.
const LatamSpanish = "es-419"

// SpeechLocale is the tag both speech legs carry for a brain's language key lang:
// "es-419" for "es", anything else unchanged. A bare "es" is spoken as the voice's
// own primary Spanish, which for Javier is Spain's. English stays bare on purpose:
// his only English is Spanish-accented, which is the man those demos mean.
func SpeechLocale(lang string) string {
	if lang == "es" {
		return LatamSpanish
	}
	return lang
}
