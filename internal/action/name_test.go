package action

import "testing"

func TestANameInASentence(t *testing.T) {
	for name, want := range map[string]string{
		"2.4":                                  "2.4",
		"HW 3.":                                "HW 3",
		"2.4 A core has a gap. Find the flux.": "2.4 A core has a gap. Find the…",
		"Sketch the circuit.\nThen label its nodes.":    "Sketch the circuit",
		"Pneumonoultramicroscopicsilicovolcanoconiosis": "Pneumonoultramicroscopicsilicovo…",
		"": "",
	} {
		if got := inSentence(name); got != want {
			t.Errorf("%q is %q, want %q", name, got, want)
		}
	}
}
