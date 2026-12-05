package orientation

import "sort"

func sortRecordsByID(records []ResultRecord) {
	sort.SliceStable(records, func(i, j int) bool {
		return records[i].ID < records[j].ID
	})
}

func sortDecisionsByID(decisions []DecisionRecord) {
	sort.SliceStable(decisions, func(i, j int) bool {
		return decisions[i].RecordID < decisions[j].RecordID
	})
}
