package productivity

import "testing"

func TestItemPrefixAndPublicID(t *testing.T) {
	t.Parallel()

	for _, prefix := range []string{"HS", "JWT", "A2", "LONGPREFIX"} {
		if err := ValidateItemPrefix(prefix); err != nil {
			t.Errorf("%s: %v", prefix, err)
		}
	}

	for _, prefix := range []string{"", "A", "jwt", "HS-", "2HS", "HS_1", "LONGPREFIX1", "H S"} {
		if ValidateItemPrefix(prefix) == nil {
			t.Errorf("accepted invalid prefix %q", prefix)
		}
	}

	for input, want := range map[string]string{
		"jwt-12": "JWT-12", "hs-798": "HS-798",
		"JWT-012": "", "JWT-0": "", "X-1": "", "JWT_12": "",
	} {
		if got := NormalizeItemPublicID(input); got != want {
			t.Errorf("NormalizeItemPublicID(%q) = %q, want %q", input, got, want)
		}
	}
}
