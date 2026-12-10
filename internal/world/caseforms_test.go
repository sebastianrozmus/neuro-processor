package world

import (
	"encoding/json"
	"testing"
)

func TestCurrencyCaseFormsAreKeptOnlyWhole(t *testing.T) {
	var spec Spec
	if err := json.Unmarshal([]byte(`{"currency": "brzdęków", "currency_case_forms": {
		"dop": ["brzdęka", "brzdęków"], "cel": ["brzdękowi", "brzdękom"],
		"narz": ["brzdękiem", "brzdękami"], "msc": ["brzdęku", "brzdękach"], "inne": ["x"]}}`), &spec); err != nil {
		t.Fatal(err)
	}

	got := caseForms(spec.CurrencyCaseForms)
	if len(got) != 4 || got["dop"][1] != "brzdęków" || got["msc"][0] != "brzdęku" || got["inne"] != nil {
		t.Errorf("whole forms: %v", got)
	}

	for _, broken := range []map[string][]string{
		{"dop": {"brzdęka", "brzdęków"}},
		{"dop": {"brzdęka"}, "cel": {"a", "b"}, "narz": {"a", "b"}, "msc": {"a", "b"}},
		{"dop": {"", "b"}, "cel": {"a", "b"}, "narz": {"a", "b"}, "msc": {"a", "b"}},
	} {
		if got := caseForms(broken); got != nil {
			t.Errorf("%v should be dropped, got %v", broken, got)
		}
	}
}
