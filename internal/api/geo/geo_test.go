package geo

import (
	"slices"
	"testing"
)

func TestGetFranceMap(t *testing.T) {
	fm, err := GetFranceMap()
	if err != nil {
		t.Fatalf("GetFranceMap error: %v", err)
	}
	if len(fm.Depts) < 96 {
		t.Fatalf("expected at least 96 départements, got %d", len(fm.Depts))
	}
	if fm.ViewBox == "" {
		t.Fatalf("expected non-empty viewBox")
	}
}

func TestGetCircoDetail(t *testing.T) {
	cases := []struct {
		dept        string
		circo       string
		wantDept    string
		wantCommune string
		wantCircos  bool
	}{
		{dept: "84", circo: "1", wantDept: "84", wantCommune: "Avignon", wantCircos: true},
		{dept: "84", circo: "01", wantDept: "84", wantCommune: "Le Pontet", wantCircos: true},
		{dept: "2a", circo: "1", wantDept: "2A", wantCommune: "Ajaccio", wantCircos: true},
		{dept: "974", circo: "1", wantDept: "974", wantCommune: "Saint-Denis", wantCircos: true},
	}

	for _, tc := range cases {
		detail, ok, err := GetCircoDetail(tc.dept, tc.circo)
		if err != nil {
			t.Fatalf("GetCircoDetail(%q, %q) error: %v", tc.dept, tc.circo, err)
		}
		if !ok {
			t.Fatalf("GetCircoDetail(%q, %q) not found", tc.dept, tc.circo)
		}
		if detail.DepartementCode != tc.wantDept {
			t.Fatalf("got dept %q, want %q", detail.DepartementCode, tc.wantDept)
		}
		if tc.wantCircos && len(detail.Circonscriptions) == 0 {
			t.Fatalf("expected circonscriptions shapes for %s", tc.dept)
		}
		if !slices.Contains(detail.Communes, tc.wantCommune) {
			t.Fatalf("expected commune %q in %v", tc.wantCommune, detail.Communes)
		}
	}
}
