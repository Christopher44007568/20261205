package region

import "uid5-0030/internal/model"

func germany() model.RegionFormat {
	return model.RegionFormat{
		Code:   "DE",
		Name:   "Germany",
		Locale: "de",
		Dir:    "ltr",
		Fields: []model.FieldDef{
			field("name", true,
				lbl("Full name", "姓名", "الاسم الكامل", "שם מלא", "氏名", "Vollständiger Name"),
				ph("Erika Mustermann", "艾瑞卡·穆斯特曼", "إيريكا موسترمان", "אריקה מוסטרמן", "エリカ・ムスターマン", "Erika Mustermann")),
			field("street1", true,
				lbl("Street and number", "街道和门牌号", "الشارع ورقم المبنى", "רחוב ומספר", "通り・番地", "Straße und Hausnummer"),
				ph("Hauptstr. 12", "主街12号", "12 شارع هاوبت", "רחוב האופט 12", "ハウプト通り12", "Hauptstr. 12")),
			field("street2", false,
				lbl("Address suffix", "地址补充", "ملحق العنوان", "תוספת כתובת", "住所補足", "Adresszusatz"),
				ph("Wohnung 4B", "4B公寓", "شقة 4ب", "דירה 4ב", "4B号室", "Wohnung 4B")),
			field("postal", true,
				lbl("Postal code", "邮政编码", "الرمز البريدي", "מיקוד", "郵便番号", "Postleitzahl"),
				ph("10115", "10115", "10115", "10115", "10115", "10115")),
			field("city", true,
				lbl("City", "城市", "المدينة", "עיר", "市", "Ort"),
				ph("Berlin", "柏林", "برلين", "ברלין", "ベルリン", "Berlin")),
			field("country", false,
				lbl("Country", "国家/地区", "الدولة", "מדינה", "国名", "Land"),
				ph("Deutschland", "德国", "ألمانيا", "גרמניה", "ドイツ", "Deutschland")),
		},
		Postal: postal("postal", `^\d{5}$`, "10115", true, 5,
			lbl("Postal code", "邮政编码", "الرمز البريدي", "מיקוד", "郵便番号", "Postleitzahl")),
		Preview: []model.PreviewLine{
			{Keys: []string{"name"}, Sep: " "},
			{Keys: []string{"street1", "street2"}, Sep: ", "},
			{Keys: []string{"postal", "city"}, Sep: " "},
			{Keys: []string{"country"}, Sep: " "},
		},
	}
}
