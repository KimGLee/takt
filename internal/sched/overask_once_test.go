package sched

import (
	"testing"

	"takt.now/takt/internal/model"
)

func TestOneRunThatUsedFarLessThanItAskedSaysSo(t *testing.T) {
	cases := []struct {
		name  string
		asked int
		peak  int
		want  string
	}{
		{"a render that asked 16 GB and used 3.1", 16384, 3174, "this job used 3.1 GB of the 16 GB it asked; next time omit --mem and Takt sizes it from this run, or ask --mem 4G"},
		{"a boot check that asked 3 GB and used 824 MB", 3072, 824, "this job used 824 MB of the 3 GB it asked; next time omit --mem and Takt sizes it from this run, or ask --mem 2G"},
		{"used most of it", 16896, 14848, ""},
		{"under half, but less than 2 GB apart", 2048, 700, ""},
		{"no measurement", 16384, 0, ""},
	}
	for _, tc := range cases {
		j := model.Job{Project: "volata", Kind: "render", Needs: model.Needs{MemMB: tc.asked}, PeakMemMB: tc.peak}
		if got := OverAskHint(j, nil); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
	// With nothing asked, Takt sized it: there is no --mem to drop.
	if got := OverAskHint(model.Job{Kind: "render", PeakMemMB: 500}, nil); got != "" {
		t.Errorf("unsized job: %q", got)
	}
}
