package region

import "uid5-0030/internal/model"

func india() model.RegionFormat {
	return model.RegionFormat{
		Code:   "IN",
		Name:   "India",
		Locale: "en",
		Dir:    "ltr",
		Fields: []model.FieldDef{
			field("name", true,
				lbl("Full name", "姓名", "الاسم الكامل", "שם מלא", "氏名", "Vollständiger Name"),
				ph("Priya Sharma", "普里亚·夏尔马", "بريا شارما", "פריה שארמה", "プリヤ・シャルマ", "Priya Sharma")),
			field("street1", true,
				lbl("House / flat and street", "门牌号/公寓与街道", "المنزل / الشقة والشارع", "בית / דירה ורחוב", "建物・通り", "Haus / Wohnung und Straße"),
				ph("Flat 302, Lotus Residency", "莲花公寓302室", "شقة 302، لوتس", "דירה 302, לוטוס", "ロータス・レジデンス302", "Wohnung 302, Lotus Residenz")),
			field("district", true,
				lbl("District / area", "区/区域", "الحي / المنطقة", "רובע / אזור", "地区", "Stadtteil / Gebiet"),
				ph("Bandra West", "班德拉西区", "باندرا ويست", "בנדרה מערב", "バンドラ・ウェスト", "Bandra West")),
			field("city", true,
				lbl("City / town", "城市/城镇", "المدينة / البلدة", "עיר / עיירה", "市・町", "Stadt / Ort"),
				ph("Mumbai", "孟买", "مومباي", "מומבאי", "ムンバイ", "Mumbai")),
			field("state", true,
				lbl("State", "邦", "الولاية", "מדינה", "州", "Bundesstaat"),
				ph("Maharashtra", "马哈拉施特拉邦", "ماهاراشترا", "מהרשטרה", "マハラシュトラ州", "Maharashtra")),
			field("postal", true,
				lbl("PIN code", "邮政编码", "الرمز البريدي", "מיקוד", "郵便番号", "PIN-Code"),
				ph("400050", "400050", "400050", "400050", "400050", "400050")),
			field("country", false,
				lbl("Country", "国家/地区", "الدولة", "מדינה", "国名", "Land"),
				ph("India", "印度", "الهند", "הודו", "インド", "Indien")),
		},
		Postal: postal("postal", `^\d{6}$`, "400050", true, 7,
			lbl("PIN code", "邮政编码", "الرمز البريدي", "מיקוד", "郵便番号", "PIN-Code")),
		Preview: []model.PreviewLine{
			{Keys: []string{"name"}, Sep: " "},
			{Keys: []string{"street1"}, Sep: " "},
			{Keys: []string{"district"}, Sep: " "},
			{Keys: []string{"city", "state", "postal"}, Sep: ", "},
			{Keys: []string{"country"}, Sep: " "},
		},
	}
}
