package httpx

import (
	"testing"

	"uid5-0030/internal/region"
)

func completeValues(regionCode string) map[string]string {
	switch regionCode {
	case "US":
		return map[string]string{
			"name": "Jane", "street1": "1 Market St", "city": "SF",
			"state": "CA", "postal": "94105", "country": "US",
		}
	case "SA":
		return map[string]string{
			"name": "أحمد", "street1": "طريق الملك", "district": "العليا",
			"city": "الرياض", "country": "SA",
		}
	default:
		return map[string]string{}
	}
}

func TestValidateAcceptsCompleteAddress(t *testing.T) {
	validator := NewValidator()
	result := validator.Validate("US", completeValues("US"))
	if !result.Valid {
		t.Fatalf("expected valid, got errors %+v", result.Errors)
	}
}

func TestRequiredMissingIsErrorNotDefault(t *testing.T) {
	validator := NewValidator()
	result := validator.Validate("US", map[string]string{})
	if result.Valid {
		t.Fatal("empty draft must not validate")
	}
	found := false
	for _, e := range result.Errors {
		if e.Key == "name" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing required name should be reported, never defaulted")
	}
}

func TestPostalRuleChangesAreRecomputed(t *testing.T) {
	validator := NewValidator()
	us := validator.Validate("US", map[string]string{"postal": "100020"})
	if us.Valid {
		t.Fatal("6-digit CN postal must fail the US ZIP rule")
	}
	cn := validator.Validate("CN", completeCNWith("100020"))
	if !cn.Valid {
		t.Fatalf("6-digit postal should pass CN rule: %+v", cn.Errors)
	}
}

func completeCNWith(postal string) map[string]string {
	return map[string]string{
		"country": "CN", "postal": postal, "province": "GD", "city": "SZ",
		"district": "NS", "street1": "88 Keji", "name": "Zhang", "mobile": "13800000000",
	}
}

func TestOptionalPostalAllowsEmpty(t *testing.T) {
	validator := NewValidator()
	format, _ := region.ByCode("SA")
	if valid, _ := validator.CheckPostal(format, ""); !valid {
		t.Fatal("empty optional SA postal should be valid")
	}
	if valid, _ := validator.CheckPostal(format, "abc"); valid {
		t.Fatal("non-numeric SA postal should fail")
	}
}
