package region

import "uid5-0030/internal/model"

func china() model.RegionFormat {
	return model.RegionFormat{
		Code:   "CN",
		Name:   "China",
		Locale: "zh",
		Dir:    "ltr",
		Fields: []model.FieldDef{
			field("country", true,
				lbl("Country", "国家/地区", "الدولة", "מדינה", "国名", "Land"),
				ph("China", "中国", "الصين", "סין", "中国", "China")),
			field("postal", true,
				lbl("Postal code", "邮政编码", "الرمز البريدي", "מיקוד", "郵便番号", "Postleitzahl"),
				ph("100020", "100020", "100020", "100020", "100020", "100020")),
			field("province", true,
				lbl("Province", "省", "المقاطعة", "מחוז", "省", "Provinz"),
				ph("Guangdong", "广东省", "قوانغدونغ", "גואנגדונג", "広東省", "Guangdong")),
			field("city", true,
				lbl("City", "城市", "المدينة", "עיר", "市", "Stadt"),
				ph("Shenzhen", "深圳市", "شنتشن", "שנג׳ן", "深セン市", "Shenzhen")),
			field("district", true,
				lbl("District", "区/县", "الحي", "רובע", "区・県", "Stadtbezirk"),
				ph("Nanshan", "南山区", "نانشان", "נאנשאן", "南山区", "Nanshan")),
			field("street1", true,
				lbl("Street address", "街道地址", "عنوان الشارع", "כתובת רחוב", "住所", "Straßenadresse"),
				ph("Keji South Rd 88", "科技南八路88号", "88 شارع كيجي", "רחוב קג׳י 88", "科技南路88号", "Keji-Süd-Str. 88")),
			field("name", true,
				lbl("Recipient name", "收件人", "اسم المستلم", "שם הנמען", "受取人", "Empfänger"),
				ph("Zhang San", "张三", "تشانغ سان", "ג׳אנג סאן", "張三", "Zhang San")),
			field("mobile", true,
				lbl("Mobile number", "手机号码", "رقم الجوال", "נייד", "携帯番号", "Mobilnummer"),
				ph("138 0000 0000", "138 0000 0000", "0512 345 6789", "050-1234567", "090-1234-5678", "0151 23456789")),
		},
		Postal: postal("postal", `^\d{6}$`, "100020", true, 6,
			lbl("Postal code", "邮政编码", "الرمز البريدي", "מיקוד", "郵便番号", "Postleitzahl")),
		Preview: []model.PreviewLine{
			{Keys: []string{"postal"}, Sep: " "},
			{Keys: []string{"country", "province", "city", "district"}, Sep: ""},
			{Keys: []string{"street1"}, Sep: " "},
			{Keys: []string{"name"}, Sep: " "},
			{Keys: []string{"mobile"}, Sep: " "},
		},
	}
}
