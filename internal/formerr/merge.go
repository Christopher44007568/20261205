package formerr

// FieldGroup is the merge result for one field. Records retain their original
// first-occurrence order; Primary is the record shown as the field headline.
type FieldGroup struct {
	Field        FieldKey
	Records      []ErrorRecord
	Primary      ErrorRecord
	PrimaryIndex int
	FirstAt      int
}

// MergeByField groups records by Field while preserving first-occurrence order
// of fields and of records within a group. The primary error of a group is the
// most severe record; ties keep the earliest occurrence.
func MergeByField(records []ErrorRecord) []FieldGroup {
	groups := make([]*FieldGroup, 0)
	indexByField := make(map[FieldKey]int)

	for position, record := range records {
		field := record.Field
		groupIndex, exists := indexByField[field]
		if !exists {
			group := &FieldGroup{
				Field:        field,
				FirstAt:      position,
				Primary:      record,
				PrimaryIndex: 0,
			}
			group.Records = append(group.Records, record)
			indexByField[field] = len(groups)
			groups = append(groups, group)
			continue
		}

		group := groups[groupIndex]
		group.Records = append(group.Records, record)
		if NormalizeSeverity(record.Severity).Rank() > NormalizeSeverity(group.Primary.Severity).Rank() {
			group.Primary = record
			group.PrimaryIndex = len(group.Records) - 1
		}
	}

	result := make([]FieldGroup, 0, len(groups))
	for _, group := range groups {
		result = append(result, *group)
	}
	return result
}

// SelectFocusGroup returns the group whose primary error should own form
// focus: highest severity first, ties broken by earliest field occurrence.
// The decision is purely structural and therefore identical in every locale.
func SelectFocusGroup(groups []FieldGroup) *FieldGroup {
	if len(groups) == 0 {
		return nil
	}
	focus := &groups[0]
	for i := 1; i < len(groups); i++ {
		candidate := &groups[i]
		focusRank := NormalizeSeverity(focus.Primary.Severity).Rank()
		candidateRank := NormalizeSeverity(candidate.Primary.Severity).Rank()
		if candidateRank > focusRank || (candidateRank == focusRank && candidate.FirstAt < focus.FirstAt) {
			focus = candidate
		}
	}
	return focus
}
