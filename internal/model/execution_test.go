package model

import "testing"

func TestExecutionUsesRecordedPlacement(t *testing.T) {
	for _, tc := range []struct {
		job  Job
		want string
	}{
		{Job{Here: true}, ""},
		{Job{Machine: "box", Here: true}, "local checkout"},
		{Job{Machine: "box", Container: &Container{Source: "Dockerfile"}}, "container from Dockerfile"},
		{Job{Machine: "box", Container: &Container{Source: "takt.yml"}}, "container from takt.yml"},
		{Job{Machine: "mac", VM: "Linux VM", Container: &Container{Source: ".devcontainer/devcontainer.json"}}, "container from .devcontainer/devcontainer.json in Linux VM"},
		{Job{Machine: "mac", SnapshotRef: "s", Needs: Needs{Features: []string{"metal"}}}, "native macOS"},
		{Job{Machine: "pc", SnapshotRef: "s", Needs: Needs{Features: []string{"windows"}}}, "native Windows"},
		{Job{Machine: "pc", VM: "Windows VM", SnapshotRef: "s", Needs: Needs{Features: []string{"windows"}}}, "Windows VM"},
		{Job{Machine: "mac", VM: "macOS VM"}, "macOS VM"},
	} {
		if got := tc.job.Execution(); got != tc.want {
			t.Errorf("execution = %q, want %q", got, tc.want)
		}
	}
}
