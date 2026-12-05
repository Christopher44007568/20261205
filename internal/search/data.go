package search

import "sort"

var SupportedLocales = []string{"en-US", "fr-FR", "de-DE", "pt-BR", "es-ES"}

func IsSupportedLocale(locale string) bool {
	for _, supported := range SupportedLocales {
		if supported == locale {
			return true
		}
	}
	return false
}

func localizedContent(title, subtitle, category string, aliases, tags []string) LocalizedContent {
	return LocalizedContent{
		Title:    title,
		Subtitle: subtitle,
		Category: category,
		Aliases:  aliases,
		Tags:     tags,
	}
}

func allLocales(english LocalizedContent, overrides map[string]LocalizedContent) map[string]LocalizedContent {
	result := map[string]LocalizedContent{"en-US": english}
	for locale, content := range overrides {
		result[locale] = content
	}
	return result
}

func cloneRecords(records []Record) []Record {
	cloned := make([]Record, len(records))
	for i, record := range records {
		cloned[i] = record
		cloned[i].Localized = make(map[string]LocalizedContent, len(record.Localized))
		for locale, content := range record.Localized {
			content.Aliases = append([]string(nil), content.Aliases...)
			content.Tags = append([]string(nil), content.Tags...)
			cloned[i].Localized[locale] = content
		}
	}
	return cloned
}

func BaseRecords() []Record {
	records := []Record{
		{
			ID: "cafe-mont-royal", Kind: "place", Emoji: "☕", Revision: 7,
			Localized: allLocales(
				localizedContent(
					"Café Mont-Royal",
					"Coffee house · Plateau",
					"Coffee",
					[]string{"Cafe Mont Royal", "Mont-Royal Cafe", "Le Plateau Cafe"},
					[]string{"terrace", "espresso"},
				),
				map[string]LocalizedContent{
					"fr-FR": localizedContent(
						"Café Mont-Royal",
						"Maison de café · Plateau",
						"Café",
						[]string{"Café du Plateau", "Mont-Royal Café"},
						[]string{"terrasse", "torréfaction"},
					),
					"de-DE": localizedContent(
						"Café Mont-Royal",
						"Kaffeehaus am Plateau",
						"Kaffee",
						[]string{"Kaffeehaus Plateau"},
						[]string{"Terrasse", "Espresso"},
					),
					"pt-BR": localizedContent(
						"Café Mont-Royal",
						"Cafeteria no Plateau",
						"Café",
						[]string{"Cafeteria do Plateau"},
						[]string{"terraço", "espresso"},
					),
					"es-ES": localizedContent(
						"Café Mont-Royal",
						"Cafetería del Plateau",
						"Café",
						[]string{"Cafetería Mont-Royal"},
						[]string{"terraza", "espresso"},
					),
				},
			),
		},
		{
			ID: "cafe-de-flore", Kind: "place", Emoji: "🥐", Revision: 5,
			Localized: allLocales(
				localizedContent(
					"Café de Flore",
					"Literary café · Saint-Germain",
					"Coffee",
					[]string{"Flore", "Cafe de Flore Paris"},
					[]string{"historic", "seating"},
				),
				map[string]LocalizedContent{
					"fr-FR": localizedContent(
						"Café de Flore",
						"Café littéraire · Saint-Germain",
						"Café",
						[]string{"Flore", "Café de Flore Paris"},
						[]string{"historique", "terrasse"},
					),
					"de-DE": localizedContent(
						"Café de Flore",
						"Literarisches Kaffeehaus · Saint-Germain",
						"Kaffee",
						[]string{"Flore"},
						[]string{"historisch", "Sitzplätze"},
					),
					"pt-BR": localizedContent(
						"Café de Flore",
						"Café literário · Saint-Germain",
						"Café",
						[]string{"Flore"},
						[]string{"histórico", "assentos"},
					),
					"es-ES": localizedContent(
						"Café de Flore",
						"Café literario · Saint-Germain",
						"Café",
						[]string{"Flore"},
						[]string{"histórico", "asientos"},
					),
				},
			),
		},
		{
			ID: "city-montreal", Kind: "city", Emoji: "🍁", Revision: 11,
			Localized: allLocales(
				localizedContent(
					"Montréal",
					"City · Québec, Canada",
					"Destination",
					[]string{"Montreal", "Mont Royal", "MTL"},
					[]string{"quebec", "french"},
				),
				map[string]LocalizedContent{
					"fr-FR": localizedContent(
						"Montréal",
						"Ville · Québec, Canada",
						"Destination",
						[]string{"Montreal", "Mont Royal", "MTL"},
						[]string{"québec", "francophone"},
					),
				},
			),
		},
		{
			ID: "city-sao-paulo", Kind: "city", Emoji: "🌆", Revision: 9,
			Localized: allLocales(
				localizedContent(
					"São Paulo",
					"City · São Paulo, Brazil",
					"Destination",
					[]string{"Sao Paulo", "SP", "Sampa"},
					[]string{"brazil", "urban"},
				),
				map[string]LocalizedContent{
					"pt-BR": localizedContent(
						"São Paulo",
						"Cidade · São Paulo, Brasil",
						"Destino",
						[]string{"Sao Paulo", "SP", "Sampa"},
						[]string{"brasil", "urbano"},
					),
				},
			),
		},
		{
			ID: "city-zurich", Kind: "city", Emoji: "🏔️", Revision: 6,
			Localized: allLocales(
				localizedContent(
					"Zurich",
					"City · Switzerland",
					"Destination",
					[]string{"Zürich", "Zuerich", "Zurich HB"},
					[]string{"switzerland", "lake"},
				),
				map[string]LocalizedContent{
					"de-DE": localizedContent(
						"Zürich",
						"Stadt · Schweiz",
						"Reiseziel",
						[]string{"Zuerich", "Zurich HB"},
						[]string{"schweiz", "see"},
					),
					"fr-FR": localizedContent(
						"Zurich",
						"Ville · Suisse",
						"Destination",
						[]string{"Zürich", "Zuerich"},
						[]string{"suisse", "lac"},
					),
				},
			),
		},
		{
			ID: "city-new-york", Kind: "city", Emoji: "🗽", Revision: 12,
			Localized: allLocales(
				localizedContent(
					"New York",
					"City · New York, USA",
					"Destination",
					[]string{"NYC", "New York City", "Big Apple"},
					[]string{"usa", "metro"},
				),
				map[string]LocalizedContent{
					"es-ES": localizedContent(
						"Nueva York",
						"Ciudad · Nueva York, EE. UU.",
						"Destino",
						[]string{"NYC", "New York", "La Gran Manzana"},
						[]string{"estados unidos", "metro"},
					),
					"fr-FR": localizedContent(
						"New York",
						"Ville · New York, États-Unis",
						"Destination",
						[]string{"NYC", "New York City", "La Grosse Pomme"},
						[]string{"états-unis", "métro"},
					),
				},
			),
		},
		{
			ID: "city-tokyo", Kind: "city", Emoji: "🗼", Revision: 8,
			Localized: allLocales(
				localizedContent(
					"Tokyo",
					"City · Japan",
					"Destination",
					[]string{"Tōkyō", "東京", "TKY"},
					[]string{"japan", "metro"},
				),
				map[string]LocalizedContent{
					"es-ES": localizedContent(
						"Tokio",
						"Ciudad · Japón",
						"Destino",
						[]string{"Tokyo", "Tōkyō", "東京"},
						[]string{"japón", "metro"},
					),
				},
			),
		},
		{
			ID: "city-rio", Kind: "city", Emoji: "🏖️", Revision: 4,
			Localized: allLocales(
				localizedContent(
					"Rio de Janeiro",
					"City · Rio de Janeiro, Brazil",
					"Destination",
					[]string{"Rio", "Río de Janeiro", "Cidade Maravilhosa"},
					[]string{"brazil", "beach"},
				),
				map[string]LocalizedContent{
					"pt-BR": localizedContent(
						"Rio de Janeiro",
						"Cidade · Rio de Janeiro, Brasil",
						"Destino",
						[]string{"Rio", "Cidade Maravilhosa"},
						[]string{"brasil", "praia"},
					),
				},
			),
		},
		{
			ID: "person-jose-alvarez", Kind: "maker", Emoji: "👨‍🍳", Revision: 3,
			Localized: allLocales(
				localizedContent(
					"José Álvarez",
					"Chef · Madrid",
					"Person",
					[]string{"Jose Alvarez", "Chef José", "Álvarez"},
					[]string{"chef", "tapas"},
				),
				map[string]LocalizedContent{
					"es-ES": localizedContent(
						"José Álvarez",
						"Chef · Madrid",
						"Persona",
						[]string{"Jose Alvarez", "Chef José", "Álvarez"},
						[]string{"chef", "tapas"},
					),
				},
			),
		},
		{
			ID: "region-aix", Kind: "region", Emoji: "🌿", Revision: 2,
			Localized: allLocales(
				localizedContent(
					"Aix-en-Provence",
					"Provence · France",
					"Region",
					[]string{"Aix", "Aix en Provence", "Aquae Sextiae"},
					[]string{"provence", "lavender"},
				),
				map[string]LocalizedContent{
					"fr-FR": localizedContent(
						"Aix-en-Provence",
						"Provence · France",
						"Région",
						[]string{"Aix", "Aix en Provence", "Aquae Sextiae"},
						[]string{"provence", "lavande"},
					),
				},
			),
		},
		{
			ID: "city-munich", Kind: "city", Emoji: "🍺", Revision: 10,
			Localized: allLocales(
				localizedContent(
					"Munich",
					"City · Bavaria, Germany",
					"Destination",
					[]string{"München", "Muenchen", "MUC"},
					[]string{"germany", "bavaria"},
				),
				map[string]LocalizedContent{
					"de-DE": localizedContent(
						"München",
						"Stadt · Bayern, Deutschland",
						"Reiseziel",
						[]string{"Muenchen", "MUC"},
						[]string{"deutschland", "bayern"},
					),
				},
			),
		},
		{
			ID: "lake-geneva", Kind: "place", Emoji: "🌊", Revision: 5,
			Localized: allLocales(
				localizedContent(
					"Lake Geneva",
					"Lake · Switzerland / France",
					"Nature",
					[]string{"Lac Léman", "Lake Leman", "Leman"},
					[]string{"alps", "lake"},
				),
				map[string]LocalizedContent{
					"fr-FR": localizedContent(
						"Lac Léman",
						"Lac · Suisse / France",
						"Nature",
						[]string{"Léman", "Lake Geneva", "Lac de Genève"},
						[]string{"alpes", "lac"},
					),
					"de-DE": localizedContent(
						"Genfersee",
						"See · Schweiz / Frankreich",
						"Natur",
						[]string{"Lac Léman", "Lake Geneva"},
						[]string{"alpen", "see"},
					),
				},
			),
		},
	}
	sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
	return records
}
