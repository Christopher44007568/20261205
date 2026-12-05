package region

import "uid5-0030/internal/model"

func israel() model.RegionFormat {
	return model.RegionFormat{
		Code:   "IL",
		Name:   "Israel",
		Locale: "he",
		Dir:    "rtl",
		Fields: []model.FieldDef{
			field("name", true,
				lbl("Full name", "姓名", "الاسم الكامل", "שם מלא", "氏名", "Vollständiger Name"),
				ph("Yael Cohen", "雅艾尔·科恩", "يائيل كوهين", "יעל כהן", "ヤエル・コーエン", "Yael Cohen")),
			field("street1", true,
				lbl("Street and number", "街道与门牌号", "الشارع ورقم المبنى", "רחוב ומספר", "通りと番地", "Straße und Hausnummer"),
				ph("Herzl St 12", "赫茨尔街12号", "12 شارع هرتسل", "רחוב הרצל 12", "ヘルツル通り12", "Herzl-Str. 12")),
			field("street2", false,
				lbl("Apartment", "公寓", "الشقة", "דירה", "部屋番号", "Wohnung")),
			field("city", true,
				lbl("City", "城市", "المدينة", "עיר", "市", "Stadt"),
				ph("Tel Aviv-Yafo", "特拉维夫-雅法", "تل أبيب", "תל אביב-יפו", "テルアビブ・ヤフォ", "Tel Aviv-Jaffa")),
			field("postal", true,
				lbl("Postal code", "邮政编码", "الرمز البريدي", "מיקוד", "郵便番号", "Postleitzahl"),
				ph("6123401", "6123401", "6123401", "6123401", "6123401", "6123401")),
			field("country", false,
				lbl("Country", "国家/地区", "الدولة", "מדינה", "国名", "Land"),
				ph("Israel", "以色列", "إسرائيل", "ישראל", "イスラエル", "Israel")),
		},
		Postal: postal("postal", `^\d{7}$`, "6123401", true, 7,
			lbl("Postal code", "邮政编码", "الرمز البريدي", "מיקוד", "郵便番号", "Postleitzahl")),
		Preview: []model.PreviewLine{
			{Keys: []string{"name"}, Sep: " "},
			{Keys: []string{"street1", "street2"}, Sep: ", "},
			{Keys: []string{"postal"}, Sep: " "},
			{Keys: []string{"city"}, Sep: " "},
			{Keys: []string{"country"}, Sep: " "},
		},
	}
}
