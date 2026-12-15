package model

import (
	"slices"
	"testing"
)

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

func TestResolveExecution(t *testing.T) {
	for _, tc := range []struct{ policy, feature, want string }{
		{"native", "", "linux-native"}, {"native", "xcode", "macos-native"}, {"native", "windows", "windows-native"},
		{"isolated", "metal", "macos-vm"}, {"isolated", "windows", "windows-vm"},
		{"sandbox", "", "linux-sandbox"}, {"sandbox", "darwin", "macos-native"}, {"sandbox", "windows", "windows-native"},
	} {
		j := Job{Isolation: tc.policy}
		if tc.feature != "" {
			j.Needs.Features = []string{tc.feature}
		}
		if err := j.ResolveExecution(); err != nil {
			t.Fatal(err)
		}
		size := len(j.Needs.Features)
		if !slices.Contains(j.Needs.Features, tc.want) || j.Needs.Sandbox() != (tc.policy == "sandbox") {
			t.Errorf("%+v => %v", tc, j.Needs.Features)
		}
		if err := j.ResolveExecution(); err != nil || len(j.Needs.Features) != size {
			t.Fatalf("resolution changed on retry: %v %v", err, j.Needs.Features)
		}
	}
	for _, j := range []Job{
		{Isolation: "sandbox", Needs: Needs{Features: []string{"metal"}}},
		{Isolation: "unknown"}, {Here: true, Isolation: "isolated"}, {Isolation: "sandbox", Needs: Needs{Features: []string{"windows-vm"}}}, {Isolation: "native", Needs: Needs{Features: []string{"macos-vm"}}},
	} {
		if j.ResolveExecution() == nil {
			t.Fatalf("allowed %+v", j)
		}
	}
}
