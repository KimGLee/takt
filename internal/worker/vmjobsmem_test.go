//go:build !windows

package worker

import "testing"

func TestParseDockerStats(t *testing.T) {
	out := "takt-20261214-190321-daac80c8-r0\t1.5GiB / 7.6GiB\t212.46%\n" +
		"takt-20261214-190321-daac80c8-r0-db-1\t212MiB / 4GiB\n" +
		"takt-20261214-185636-8db08efc-r2\t640.2MiB / 2GiB\n" +
		"buildx_buildkit_default\t90MiB / 7.6GiB\n\n"
	got, cores := parseDockerStats(out)
	if cores["20261214-190321-daac80c8"] != 2.1 {
		t.Fatalf("cores %v", cores)
	}
	if len(got) != 2 || got["20261214-190321-daac80c8"] != 1536 || got["20261214-185636-8db08efc"] != 640 {
		t.Fatalf("parsed %v", got)
	}
	for s, want := range map[string]int{"512MiB": 512, "2GiB": 2048, "1048576B": 1, "0B": 0, "junk": 0} {
		if mb := parseMemSize(s); mb != want {
			t.Errorf("parseMemSize(%q) = %d, want %d", s, mb, want)
		}
	}
}
