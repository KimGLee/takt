package herdr

import (
	"slices"
	"testing"
)

func TestHerdrPlan(t *testing.T) {
	existing := []machine{
		{"personal", "ssh personal", true},
		{"edited", "custom command", true},
		{"alias", via("alias"), false},
		{"gone", via("gone"), true},
		{"sleeping", via("sleeping"), true},
	}
	got, err := plan(map[string]bool{"edited": true, "sleeping": false, "new": true, "waiting": false}, existing)
	want := []change{{"conflict", "edited"}, {"remove", "gone"}, {"add", "new"}, {"offline", "waiting"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("changes %v, %v", got, err)
	}
	for _, name := range []string{"-o", "a;echo", "a b", "a/b", "a\n", ""} {
		if got, err := plan(map[string]bool{name: true}, existing); err == nil || got != nil {
			t.Fatalf("accepted %q", name)
		}
	}
	if _, err := plan(nil, append(existing, existing[0])); err == nil {
		t.Fatal("accepted duplicate names")
	}
}
