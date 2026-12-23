package an

import (
	"encoding/json"
	"testing"
)

func TestStringUnmarshal(t *testing.T) {
	input := `{
		"plain": "PA1234",
		"nullVal": null,
		"emptyObj": {},
		"xsiNil": {"@xmlns:xsi": "http://www.w3.org/2001/XMLSchema-instance", "@xsi:nil": "true"},
		"textObj": {"@xsi:type": "IdActeur_type", "#text": "PA885800"},
		"dateVal": "2025-07-02T00:00:00.000+02:00",
		"leg": "17"
	}`
	var out struct {
		Plain    String `json:"plain"`
		NullVal  String `json:"nullVal"`
		EmptyObj String `json:"emptyObj"`
		XsiNil   String `json:"xsiNil"`
		TextObj  String `json:"textObj"`
		DateVal  String `json:"dateVal"`
		Leg      String `json:"leg"`
	}
	if err := json.Unmarshal([]byte(input), &out); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if out.Plain.Str() != "PA1234" {
		t.Fatalf("expected PA1234, got %q", out.Plain)
	}
	if out.NullVal.Ptr() != nil || out.EmptyObj.Ptr() != nil || out.XsiNil.Ptr() != nil {
		t.Fatalf("expected nil pointers for empty/null/xsi:nil values")
	}
	if out.TextObj.Str() != "PA885800" {
		t.Fatalf("expected PA885800, got %q", out.TextObj)
	}
	if d := out.DateVal.DatePtr(); d == nil || d.Year() != 2025 || d.Month() != 7 || d.Day() != 2 {
		t.Fatalf("unexpected date: %v", d)
	}
	if leg := out.Leg.Int16Ptr(); leg == nil || *leg != 17 {
		t.Fatalf("expected 17, got %v", leg)
	}
}

func TestOneOrManyUnmarshal(t *testing.T) {
	type item struct {
		UID String `json:"uid"`
	}
	var single struct {
		Items OneOrMany[item] `json:"items"`
	}
	if err := json.Unmarshal([]byte(`{"items": {"uid": "PO1"}}`), &single); err != nil {
		t.Fatalf("single unmarshal failed: %v", err)
	}
	if len(single.Items) != 1 || single.Items[0].UID.Str() != "PO1" {
		t.Fatalf("unexpected single: %+v", single.Items)
	}

	var many struct {
		Items OneOrMany[item] `json:"items"`
	}
	if err := json.Unmarshal([]byte(`{"items": [{"uid": "PO1"}, {"uid": "PO2"}]}`), &many); err != nil {
		t.Fatalf("many unmarshal failed: %v", err)
	}
	if len(many.Items) != 2 || many.Items[1].UID.Str() != "PO2" {
		t.Fatalf("unexpected many: %+v", many.Items)
	}

	var empty struct {
		Items OneOrMany[item] `json:"items"`
	}
	if err := json.Unmarshal([]byte(`{"items": {}}`), &empty); err != nil {
		t.Fatalf("empty unmarshal failed: %v", err)
	}
	if len(empty.Items) != 0 {
		t.Fatalf("expected 0 items, got %d", len(empty.Items))
	}
}
