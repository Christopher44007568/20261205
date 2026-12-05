package region

import "uid5-0030/internal/model"

func japan() model.RegionFormat {
	return model.RegionFormat{
		Code:   "JP",
		Name:   "Japan",
		Locale: "ja",
		Dir:    "ltr",
		Fields: []model.FieldDef{
			field("postal", true,
				lbl("Postal code", "邮政编码", "الرمز البريدي", "מיקוד", "郵便番号", "Postleitzahl"),
				ph("150-0002", "150-0002", "150-0002", "150-0002", "150-0002", "150-0002")),
			field("state", true,
				lbl("Prefecture", "都道府县", "المحافظة", "מחוז", "都道府県", "Präfektur"),
				ph("Tokyo", "东京都", "طوكيو", "טוקיו", "東京都", "Tokio")),
			field("city", true,
				lbl("City / ward", "市/区", "المدينة / الحي", "עיר / רובע", "市区町村", "Stadt / Bezirk"),
				ph("Shibuya-ku", "涩谷区", "شيبويا", "שיבויה", "渋谷区", "Shibuya")),
			field("street1", true,
				lbl("Address (block)", "街区地址", "الحي والمبنى", "רחוב ובניין", "町名・番地", "Adresse (Block)"),
				ph("Shibuya 1-2-3", "涩谷1-2-3", "1-2-3 شيبويا", "1-2-3 שיבויה", "渋谷1-2-3", "Shibuya 1-2-3")),
			field("street2", false,
				lbl("Building / room", "建筑/房间", "المبنى / الغرفة", "בניין / חדר", "建物名・部屋番号", "Gebäude / Zimmer"),
				ph("Shibuya Mansion 501", "涩谷公寓501", "مبنى شيبويا 501", "בניין שיבויה 501", "渋谷マンション501", "Shibuya Mansion 501")),
			field("name", true,
				lbl("Recipient name", "收件人", "اسم المستلم", "שם הנמען", "受取人氏名", "Empfängername"),
				ph("Taro Yamada", "山田太郎", "تارو يامادا", "טארו ימאדה", "山田 太郎", "Taro Yamada")),
			field("country", false,
				lbl("Country", "国家/地区", "الدولة", "מדינה", "国名", "Land"),
				ph("Japan", "日本", "اليابان", "יפן", "日本", "Japan")),
		},
		Postal: postal("postal", `^\d{3}-\d{4}$`, "150-0002", true, 8,
			lbl("Postal code", "邮政编码", "الرمز البريدي", "מיקוד", "郵便番号", "Postleitzahl")),
		Preview: []model.PreviewLine{
			{Keys: []string{"postal"}, Sep: " "},
			{Keys: []string{"state", "city", "street1", "street2"}, Sep: ""},
			{Keys: []string{"name"}, Sep: " "},
			{Keys: []string{"country"}, Sep: " "},
		},
	}
}
