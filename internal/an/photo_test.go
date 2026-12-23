package an

import "testing"

func TestPhotoURL(t *testing.T) {
	tests := []struct {
		name string
		uid  string
		leg  int16
		want string
	}{
		{
			name: "valid 17th legislature",
			uid:  "PA842105",
			leg:  17,
			want: "https://www.assemblee-nationale.fr/dyn/static/tribun/17/photos/842105.jpg",
		},
		{
			name: "valid 14th legislature",
			uid:  "PA605069",
			leg:  14,
			want: "https://www.assemblee-nationale.fr/dyn/static/tribun/14/photos/605069.jpg",
		},
		{
			name: "zero legislature",
			uid:  "PA842105",
			leg:  0,
			want: "",
		},
		{
			name: "invalid prefix",
			uid:  "PO845413",
			leg:  17,
			want: "",
		},
		{
			name: "non-numeric suffix",
			uid:  "PA84210A",
			leg:  17,
			want: "",
		},
		{
			name: "empty uid",
			uid:  "",
			leg:  17,
			want: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := PhotoURL(tc.uid, tc.leg)
			if got != tc.want {
				t.Fatalf("PhotoURL(%q, %d) = %q, want %q", tc.uid, tc.leg, got, tc.want)
			}
		})
	}
}
