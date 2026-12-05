package store

func seedSchemas() []FormSchema {
	return []FormSchema{
		{
			BusinessNo: "BIZ-2026-0019",
			Title:      "عميل التسجيل المختلط / Mixed registration",
			Fields: []FieldSchema{
				{ID: "contactName", Type: "text", Required: true, Label: "الاسم الكامل", Placeholder: "أدخل الاسم الكامل"},
				{ID: "email", Type: "email", Required: true, LTRHint: true, Label: "البريد الإلكتروني", Placeholder: "name@example.com"},
				{ID: "orderNo", Type: "text", Required: true, LTRHint: true, Label: "رقم الطلب", Placeholder: "ORD-2026-0001"},
				{ID: "postalCode", Type: "text", Required: false, LTRHint: true, Label: "الرمز البريدي", Placeholder: "100081"},
				{ID: "country", Type: "select", Required: true, Label: "الدولة", Options: []string{"الإمارات", "المملكة العربية السعودية", "مصر"}},
				{ID: "notes", Type: "textarea", Required: false, Label: "ملاحظات تفصيلية طويلة جداً قد تمتد على أكثر من سطر داخل بطاقة النموذج", Placeholder: "اكتب الملاحظات هنا"},
			},
		},
		{
			BusinessNo: "BIZ-2026-0020",
			Title:      "חשבון לקוח מעורב / Mixed account",
			Fields: []FieldSchema{
				{ID: "contactName", Type: "text", Required: true, Label: "שם מלא", Placeholder: "הזן שם מלא"},
				{ID: "email", Type: "email", Required: true, LTRHint: true, Label: "דוא\"ל", Placeholder: "name@example.com"},
				{ID: "orderNo", Type: "text", Required: false, LTRHint: true, Label: "מספר הזמנה", Placeholder: "ORD-2026-0002"},
				{ID: "postalCode", Type: "text", Required: true, LTRHint: true, Label: "מיקוד", Placeholder: "9103401"},
				{ID: "phone", Type: "tel", Required: true, LTRHint: true, Label: "טלפון", Placeholder: "+972-50-123-4567"},
				{ID: "country", Type: "select", Required: true, Label: "מדינה", Options: []string{"ישראל", "ירדן", "מרוקו"}},
				{ID: "notes", Type: "textarea", Required: false, Label: "הערות ארוכות במיוחד שעשויות לגלוש למספר שורות בתוך כרטיס הטופס", Placeholder: "כתוב הערות כאן"},
			},
		},
	}
}

// SeedSnapshots returns prefilled data keyed by business number for replay.
func SeedSnapshots() []Snapshot {
	return []Snapshot{
		{
			BusinessNo: "BIZ-2026-0019",
			Values: map[string]string{
				"contactName": "خالد المنصور",
				"email":       "khalid.mansour@example.com",
				"orderNo":     "ORD-2026-0019",
				"postalCode":  "100081",
				"country":     "الإمارات",
			},
			Errors: map[string]string{
				"email": "صيغة البريد الإلكتروني غير صحيحة",
			},
			UpdatedAt: "2026-12-05T08:00:00Z",
		},
	}
}
