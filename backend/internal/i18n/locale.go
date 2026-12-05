package i18n

// IsLocale reports whether locale is one of the supported locales.
func IsLocale(locale string) bool {
	for _, candidate := range Locales {
		if candidate == locale {
			return true
		}
	}
	return false
}
