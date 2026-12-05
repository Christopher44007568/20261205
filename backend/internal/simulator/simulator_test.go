package simulator

import "testing"

func TestSimulateBatchIsDeterministic(t *testing.T) {
	ids := []string{"a", "b", "c", "d", "e", "f"}
	first := SimulateBatch("B-1", ids, 1)
	second := SimulateBatch("B-1", ids, 2)

	if first.Succeeded != 4 || first.Failed != 2 {
		t.Fatalf("unexpected counts: %+v", first)
	}
	if got := first.Failures[0].ID; got != "c" {
		t.Fatalf("first failure = %q, want c", got)
	}
	if first.RetryToken == second.RetryToken {
		t.Fatalf("retry token must change per attempt: %q", first.RetryToken)
	}
	if first.Succeeded != second.Succeeded || first.Failed != second.Failed {
		t.Fatalf("batch outcome must stay reproducible across retries")
	}
}

func TestFailureDetailEmptyOnSuccess(t *testing.T) {
	result := SimulateBatch("B-2", []string{"a", "b"}, 1)
	if FailureDetail(result) != "" {
		t.Fatalf("expected empty detail, got %q", FailureDetail(result))
	}
}
