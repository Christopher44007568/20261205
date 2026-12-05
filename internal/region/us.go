package region

import "uid5-0030/internal/model"

func unitedStates() model.RegionFormat {
	return model.RegionFormat{
		Code:   "US",
		Name:   "United States",
		Locale: "en",
		Dir:    "ltr",
		Fields: []model.FieldDef{
			field("name", true,
				lbl("Full name", "姓名", "الاسم الكامل", "שם מלא", "氏名", "Vollständiger Name"),
				ph("Jane A. Doe", "张三", "جين دو", "ג׳יין דו", "山田 太郎", "Erika Mustermann")),
			field("street1", true,
				lbl("Street address", "街道地址", "عنوان الشارع", "כתובת רחוב", "住所（番地）", "Straße und Hausnummer"),
				ph("123 Market St", "朝阳区建国路88号", "123 شارع الملك", "רחוב הרצל 12", "東京都渋谷区1-2-3", "Hauptstr. 12")),
			field("street2", false,
				lbl("Apt, suite, unit", "公寓/套房/单元", "شقة، جناح، وحدة", "דירה, סוויטה, יחידה", "建物名・部屋番号", "Adresszusatz"),
				ph("Apt 4B", "3号楼2单元501", "شقة 4ب", "דירה 4", "渋谷マンション 501", "Wohnung 4B")),
			field("city", true,
				lbl("City", "城市", "المدينة", "עיר", "市区町村", "Ort"),
				ph("San Francisco", "北京市", "الرياض", "תל אביב", "渋谷区", "Berlin")),
			field("state", true,
				lbl("State", "州", "الولاية", "מחוז", "都道府県", "Bundesland"),
				ph("CA", "北京", "منطقة الرياض", "תל אביב", "東京都", "Berlin")),
			field("postal", true,
				lbl("ZIP code", "邮政编码", "الرمز البريدي", "מיקוד", "郵便番号", "Postleitzahl"),
				ph("94105", "100020", "12643", "6123401", "150-0002", "10115")),
			field("country", true,
				lbl("Country", "国家/地区", "الدولة", "מדינה", "国名", "Land"),
				ph("United States", "中国", "المملكة العربية السعودية", "ישראל", "日本", "Deutschland")),
		},
		Postal: postal("postal", `^\d{5}(-\d{4})?$`, "94105", true, 10,
			lbl("ZIP code", "邮政编码", "الرمز البريدي", "מיקוד", "郵便番号", "Postleitzahl")),
		Preview: []model.PreviewLine{
			{Keys: []string{"name"}, Sep: " "},
			{Keys: []string{"street1", "street2"}, Sep: ", "},
			{Keys: []string{"city", "state", "postal"}, Sep: " "},
			{Keys: []string{"country"}, Sep: " "},
		},
	}
}
