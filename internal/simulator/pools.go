package simulator

func poolFor(regionCode string) dataPool {
	switch regionCode {
	case "US":
		return dataPool{
			"name":    {"Jane A. Doe", "John B. Smith", "Maria Garcia", "Robert Chen"},
			"street1": {"123 Market St", "456 Pine Ave", "789 Broadway", "101 Mission Rd"},
			"street2": {"Apt 4B", "Suite 200", "Unit 12", ""},
			"city":    {"San Francisco", "Austin", "Seattle", "Boston"},
			"state":   {"CA", "TX", "WA", "MA"},
			"country": {"United States"},
		}
	case "CN":
		return dataPool{
			"country":  {"中国"},
			"province": {"广东省", "北京市", "上海市", "浙江省"},
			"city":     {"深圳市", "北京市", "上海市", "杭州市"},
			"district": {"南山区", "朝阳区", "浦东新区", "西湖区"},
			"street1":  {"科技南八路88号", "建国路88号", "世纪大道100号", "文三路90号"},
			"name":     {"张三", "李四", "王五", "赵六"},
			"mobile":   {"138 0000 0001", "139 0000 0002", "137 0000 0003", "136 0000 0004"},
		}
	case "JP":
		return dataPool{
			"state":   {"東京都", "大阪府", "京都府", "神奈川県"},
			"city":    {"渋谷区", "大阪市中央区", "京都市東山区", "横浜市西区"},
			"street1": {"渋谷1-2-3", "道頓堀2-4-6", "祇園町3-5-7", "みなとみらい4-6-8"},
			"street2": {"渋谷マンション501", "なんばビル202", "", "横浜タワー901"},
			"name":    {"山田 太郎", "佐藤 花子", "鈴木 一郎", "高橋 美咲"},
			"country": {"日本"},
		}
	case "DE":
		return dataPool{
			"name":    {"Erika Mustermann", "Max Müller", "Hans Schmidt", "Anna Becker"},
			"street1": {"Hauptstr. 12", "Berliner Allee 7", "Goethestr. 23", "Mühlenweg 5"},
			"street2": {"Wohnung 4B", "", "Hinterhaus", "2. OG links"},
			"city":    {"Berlin", "München", "Frankfurt am Main", "Hamburg"},
			"country": {"Deutschland"},
		}
	case "SA":
		return dataPool{
			"name":     {"أحمد محمد علي", "فاطمة عبدالله", "خالد سعد الغامدي", "نورة فهد"},
			"street1":  {"مبنى 12، طريق الملك فهد", "مبنى 8، شارع التحلية", "مبنى 25، طريق الأمير محمد", "مبنى 3، شارع العليا"},
			"district": {"حي العليا", "حي النرجس", "حي الروضة", "حي الصحافة"},
			"city":     {"الرياض", "جدة", "الدمام", "مكة المكرمة"},
			"state":    {"منطقة الرياض", "منطقة مكة المكرمة", "المنطقة الشرقية", "منطقة المدينة المنورة"},
			"country":  {"المملكة العربية السعودية"},
		}
	case "AE":
		return dataPool{
			"name":    {"سارة المنصوري", "محمد الأحمد", "ليلى الكعبي", "عمر الفلاسي"},
			"street1": {"برج 4، شارع الشيخ زايد", "مبنى 12، شارع الرقة", "فيلا 8، شارع الجميرا", "برج مارينا 22"},
			"street2": {"شقة 1203، الطابق 12", "", "شقة 505", "الطابق 30"},
			"city":    {"دبي", "أبوظبي", "الشارقة", "عجمان"},
			"country": {"الإمارات العربية المتحدة"},
		}
	case "IL":
		return dataPool{
			"name":    {"יעל כהן", "דני לוי", "נועה מזרחי", "אורי ברק"},
			"street1": {"רחוב הרצל 12", "שדרות רוטשילד 45", "רחוב אלנבי 78", "דרך בגין 3"},
			"street2": {"דירה 4", "", "קומה 2", "דירה 10"},
			"city":    {"תל אביב-יפו", "ירושלים", "חיפה", "באר שבע"},
			"country": {"ישראל"},
		}
	case "IN":
		return dataPool{
			"name":     {"Priya Sharma", "Arjun Patel", "Ananya Iyer", "Rahul Verma"},
			"street1":  {"Flat 302, Lotus Residency", "House 14, Green Park", "B-7, Sunrise Apartments", "Plot 22, Sector 18"},
			"district": {"Bandra West", "Indiranagar", "Salt Lake", "Koramangala"},
			"city":     {"Mumbai", "Bengaluru", "Kolkata", "Bengaluru"},
			"state":    {"Maharashtra", "Karnataka", "West Bengal", "Karnataka"},
			"country":  {"India"},
		}
	default:
		return dataPool{}
	}
}
