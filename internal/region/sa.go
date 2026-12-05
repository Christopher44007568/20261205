package region

import "uid5-0030/internal/model"

func saudiArabia() model.RegionFormat {
	return model.RegionFormat{
		Code:   "SA",
		Name:   "Saudi Arabia",
		Locale: "ar",
		Dir:    "rtl",
		Fields: []model.FieldDef{
			field("name", true,
				lbl("Full name", "姓名", "الاسم الكامل", "שם מלא", "氏名", "Vollständiger Name"),
				ph("Jane Doe", "أحمد محمد", "أحمد محمد علي", "אחמד מוחמד", "アフマド・ムハンマド", "Ahmed Mohammed")),
			field("street1", true,
				lbl("Building number and street", "楼栋号与街道", "رقم المبنى والشارع", "מספר בניין ורחוב", "建物番号と通り", "Hausnummer und Straße"),
				ph("12 King Fahd Rd", "الملك فهد، مبنى 12", "مبنى 12، طريق الملك فهد", "בניין 12, רחוב המלך פהד", "キングファハド通り12番", "König-Fahd-Str. 12")),
			field("district", true,
				lbl("District", "街区", "الحي", "שכונה", "地区", "Stadtteil"),
				ph("Al Olaya", "العليا", "حي العليا", "שכונת אל-עולאיה", "アル・オラヤ地区", "Al Olaya")),
			field("city", true,
				lbl("City", "城市", "المدينة", "עיר", "市", "Stadt"),
				ph("Riyadh", "利雅得", "الرياض", "ריאד", "リヤド", "Riad")),
			field("state", false,
				lbl("Region", "行政区", "المنطقة", "אזור", "地域", "Region"),
				ph("Riyadh Region", "利雅得省", "منطقة الرياض", "מחוז ריאד", "リヤド州", "Region Riad")),
			field("postal", false,
				lbl("Postal code", "邮政编码", "الرمز البريدي", "מיקוד", "郵便番号", "Postleitzahl"),
				ph("12643", "12643", "12643", "12643", "12643", "12643")),
			field("country", true,
				lbl("Country", "国家/地区", "الدولة", "מדינה", "国名", "Land"),
				ph("Saudi Arabia", "沙特阿拉伯", "المملكة العربية السعودية", "ערב הסעודית", "サウジアラビア", "Saudi-Arabien")),
		},
		Postal: postal("postal", `^\d{5}$`, "12643", false, 5,
			lbl("Postal code", "邮政编码", "الرمز البريدي", "מיקוד", "郵便番号", "Postleitzahl")),
		Preview: []model.PreviewLine{
			{Keys: []string{"name"}, Sep: " "},
			{Keys: []string{"street1"}, Sep: " "},
			{Keys: []string{"district"}, Sep: " "},
			{Keys: []string{"city", "state"}, Sep: " - "},
			{Keys: []string{"postal"}, Sep: " "},
			{Keys: []string{"country"}, Sep: " "},
		},
	}
}
