package formerr_test

import (
	"testing"

	"formerr/internal/formerr"
	"formerr/internal/i18n"
)

func rec(id, field string, code i18n.Code, severity formerr.Severity) formerr.ErrorRecord {
	return formerr.ErrorRecord{ID: id, Field: formerr.FieldKey(field), Code: code, Severity: severity}
}

func TestMergeByFieldSeverityThenFirstOccurrence(t *testing.T) {
	records := []formerr.ErrorRecord{
		rec("e1", "email", "validation.required", formerr.SeverityWarning),
		rec("n1", "name", "validation.required", formerr.SeverityError),
		rec("e2", "email", "validation.email", formerr.SeverityCritical), // wins for email
		rec("e3", "email", "validation.min_length", formerr.SeverityError),
		rec("n2", "name", "validation.pattern", formerr.SeverityWarning), // tie? name primary stays n1(error)
	}
	groups := formerr.MergeByField(records)

	if len(groups) != 2 {
		t.Fatalf("groups = %d, want 2", len(groups))
	}
	if groups[0].Field != "email" || groups[1].Field != "name" {
		t.Fatalf("field order = %s, %s; want email, name (first occurrence)", groups[0].Field, groups[1].Field)
	}
	email := groups[0]
	if email.Primary.ID != "e2" || email.PrimaryIndex != 1 {
		t.Errorf("email primary = %q index %d; want e2 at index 1", email.Primary.ID, email.PrimaryIndex)
	}
	if len(email.Records) != 3 {
		t.Errorf("email record count = %d, want 3", len(email.Records))
	}
	name := groups[1]
	if name.Primary.ID != "n1" {
		t.Errorf("name primary = %q; severity tie/order should keep first error n1", name.Primary.ID)
	}

	focus := formerr.SelectFocusGroup(groups)
	if focus.Field != "email" || focus.Primary.ID != "e2" {
		t.Errorf("focus = %q/%q; want email/e2 (critical)", focus.Field, focus.Primary.ID)
	}
}

func TestMergeTieKeepsEarliestAndFieldOrder(t *testing.T) {
	records := []formerr.ErrorRecord{
		rec("a", "age", "validation.range", formerr.SeverityError),
		rec("b", "email", "validation.email", formerr.SeverityError),
		rec("c", "email", "validation.required", formerr.SeverityError),
	}
	groups := formerr.MergeByField(records)
	focus := formerr.SelectFocusGroup(groups)
	if focus.Field != "age" {
		t.Errorf("focus field = %q; equal severity must keep earliest field age", focus.Field)
	}
	if groups[1].Primary.ID != "b" {
		t.Errorf("email primary = %q; tie within field keeps first occurrence b", groups[1].Primary.ID)
	}
}

func TestMergeEmpty(t *testing.T) {
	if groups := formerr.MergeByField(nil); len(groups) != 0 {
		t.Fatalf("nil records -> %d groups", len(groups))
	}
	if focus := formerr.SelectFocusGroup(nil); focus != nil {
		t.Fatalf("nil groups focus = %v, want nil", focus)
	}
}
