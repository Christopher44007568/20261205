// Package data holds the local multilingual directory used by the simulator.
package data

// Entry is one directory record. Order in Entries is the canonical
// (unfiltered, unsorted) list order and doubles as the stable tie-breaker.
type Entry struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	City string `json:"city"`
	Note string `json:"note"`
}

// Entries is deliberately multilingual and includes case/accent/ligature
// edge cases plus collation-equal duplicates to exercise stable ordering.
var Entries = []Entry{
	{ID: 1, Name: "Müller GmbH", City: "München", Note: "德国供应商"},
	{ID: 2, Name: "Ängsholmen AB", City: "Stockholm", Note: "瑞典合作方"},
	{ID: 3, Name: "İstanbul Cafe", City: "İstanbul", Note: "土耳其餐厅"},
	{ID: 4, Name: "Ångström Lab", City: "Uppsala", Note: "瑞典实验室"},
	{ID: 5, Name: "Zürich Bank", City: "Zürich", Note: "瑞士银行"},
	{ID: 6, Name: "Örjan Reklam", City: "Göteborg", Note: "瑞典广告商"},
	{ID: 7, Name: "Işık Tekstil", City: "Ankara", Note: "土耳其纺织"},
	{ID: 8, Name: "Çınar Mobilya", City: "İzmir", Note: "土耳其家具"},
	{ID: 9, Name: "Søstrene A/S", City: "København", Note: "丹麦零售商"},
	{ID: 10, Name: "Évian Springs", City: "Évian", Note: "法国水厂"},
	{ID: 11, Name: "Æon Design", City: "London", Note: "英国设计室"},
	{ID: 12, Name: "Größe & Co", City: "Berlin", Note: "德国贸易"},
	{ID: 13, Name: "müller gmbh", City: "Wien", Note: "同名小写条目（稳定性测试）"},
	{ID: 14, Name: "MULLER GMBH", City: "Basel", Note: "同名大写条目（稳定性测试）"},
	{ID: 15, Name: "Özlem Pastane", City: "Bursa", Note: "土耳其烘焙"},
	{ID: 16, Name: "Alba Trattoria", City: "Roma", Note: "意大利餐厅"},
	{ID: 17, Name: "Åkermaskin AB", City: "Malmö", Note: "瑞典农机"},
	{ID: 18, Name: "Łódź Films", City: "Łódź", Note: "波兰制片"},
}
