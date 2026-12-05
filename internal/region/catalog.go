package region

import (
	"fmt"

	"uid5-0030/internal/model"
)

func lbl(en, zh, ar, he, ja, de string) map[string]string {
	return map[string]string{"en": en, "zh": zh, "ar": ar, "he": he, "ja": ja, "de": de}
}

func ph(en, zh, ar, he, ja, de string) map[string]string {
	return map[string]string{"en": en, "zh": zh, "ar": ar, "he": he, "ja": ja, "de": de}
}

func field(key string, required bool, labels map[string]string, placeholders ...map[string]string) model.FieldDef {
	def := model.FieldDef{Key: key, Required: required, Labels: labels}
	if len(placeholders) > 0 {
		def.Placeholders = placeholders[0]
	}
	return def
}

// Catalog returns every supported regional address format.
func Catalog() []model.RegionFormat {
	return []model.RegionFormat{
		unitedStates(),
		china(),
		japan(),
		germany(),
		saudiArabia(),
		unitedArabEmirates(),
		israel(),
		india(),
	}
}

// ByCode resolves a region format by its code.
func ByCode(code string) (model.RegionFormat, error) {
	for _, r := range Catalog() {
		if r.Code == code {
			return r, nil
		}
	}
	return model.RegionFormat{}, fmt.Errorf("unknown region %q", code)
}

func postal(key, pattern, example string, required bool, maxLength int, labels map[string]string) model.PostalRule {
	return model.PostalRule{Key: key, Pattern: pattern, MaxLength: maxLength, Example: example, Required: required, Labels: labels}
}
