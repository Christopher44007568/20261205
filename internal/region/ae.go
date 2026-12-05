package region

import "uid5-0030/internal/model"

func unitedArabEmirates() model.RegionFormat {
	return model.RegionFormat{
		Code:   "AE",
		Name:   "United Arab Emirates",
		Locale: "ar",
		Dir:    "rtl",
		Fields: []model.FieldDef{
			field("name", true,
				lbl("Full name", "姓名", "الاسم الكامل", "שם מלא", "氏名", "Vollständiger Name"),
				ph("Sara Al Mansoori", "萨拉·曼苏里", "سارة المنصوري", "שרה אל-מנסורי", "サラ・アル・マンスーリ", "Sara Al Mansoori")),
			field("street1", true,
				lbl("Street and building", "街道与楼栋", "الشارع والمبنى", "רחוב ובניין", "通りと建物", "Straße und Gebäude"),
				ph("Sheikh Zayed Rd, Tower 4", "谢赫扎耶德路4号楼", "برج 4، شارع الشيخ زايد", "מגדל 4, רחוב שייח׳ זאיד", "シェイク・ザーイド通りタワー4", "Scheich-Zayed-Str., Tower 4")),
			field("street2", false,
				lbl("Apartment / floor", "公寓/楼层", "الشقة / الطابق", "דירה / קומה", "部屋番号 / 階", "Wohnung / Etage"),
				ph("Apt 1203, 12th floor", "12层1203室", "شقة 1203، الطابق 12", "דירה 1203, קומה 12", "12階1203号室", "Wohnung 1203, 12. Stock")),
			field("city", true,
				lbl("Emirate / city", "酋长国/城市", "الإمارة / المدينة", "אמירות / עיר", "首長国 / 市", "Emirat / Stadt"),
				ph("Dubai", "迪拜", "دبي", "דובאי", "ドバイ", "Dubai")),
			field("postal", false,
				lbl("Makani / postal code (optional)", "邮编（可选）", "مكاني / الرمز البريدي (اختياري)", "מיקוד (אופציונלי)", "郵便番号（任意）", "Postleitzahl (optional)"),
				ph("00000", "00000", "00000", "00000", "00000", "00000")),
			field("country", true,
				lbl("Country", "国家/地区", "الدولة", "מדינה", "国名", "Land"),
				ph("United Arab Emirates", "阿联酋", "الإمارات العربية المتحدة", "איחוד האמירויות", "アラブ首長国連邦", "Vereinigte Arabische Emirate")),
		},
		Postal: postal("postal", `^\d{5,6}$`, "00000", false, 6,
			lbl("Makani / postal code", "邮编", "الرمز البريدي", "מיקוד", "郵便番号", "Postleitzahl")),
		Preview: []model.PreviewLine{
			{Keys: []string{"name"}, Sep: " "},
			{Keys: []string{"street1", "street2"}, Sep: "، "},
			{Keys: []string{"city"}, Sep: " "},
			{Keys: []string{"postal"}, Sep: " "},
			{Keys: []string{"country"}, Sep: " "},
		},
	}
}
