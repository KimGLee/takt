package coord

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"takt.now/takt/internal/model"
)

// ErrPinnedToMachine refuses a job that names a machine instead of what it
// needs: agents that could pin always did, and the other machines idled.
var ErrPinnedToMachine = errors.New("Takt places jobs by what they need; ask for a capability like darwin or cuda instead of a machine (or --here for this machine's running services, or --machine <name> to test one machine)")

// ErrNoWorkerHere refuses a --here job on a coordinator whose own machine
// runs no worker to run it.
var ErrNoWorkerHere = errors.New("this machine runs no Takt worker to run --here jobs; run takt setup")

// placeByNeeds turns a submission into needs Takt can place: it refuses
// machine pins as features, makes --here run on the submitting machine
// (self, when it came over the coordinator's own socket), and turns
// --machine (testing one machine, Takt's own canary) into the internal
// machine pin.
func placeByNeeds(j *model.Job, self string) error {
	if err := j.ResolveExecution(); err != nil {
		return err
	}
	if j.Needs.Sandbox() && j.WindowsDeclared() {
		return errors.New("Windows project setup requires a VM")
	}
	if j.Isolation != "" && (j.RepoID == "" || j.SnapshotRef == "") {
		return errors.New("execution policy requires a shipped git snapshot")
	}
	if j.Isolation == "isolated" && !j.Needs.Windows() && !j.Needs.Mac() && j.Container == nil {
		return errors.New("isolated portable job requires a project image")
	}
	if (j.Needs.Sandbox() || j.Needs.LinuxHost() || j.Isolation == "native") && j.Container != nil {
		return errors.New("host job conflicts with container execution")
	}
	var feats []string
	// The old plain gpu means cuda (the client said so on stderr).
	canon, _ := model.CanonicalFeatures(j.Needs.Features)
	for _, f := range canon {
		if strings.HasPrefix(f, "on:") {
			return ErrPinnedToMachine
		}
		feats = append(feats, f)
	}
	if j.Here {
		on := j.Submitter // another joined machine, over HTTPS
		if on == "" {
			on = self
		}
		if on == "" {
			return ErrNoWorkerHere
		}
		// An explicit local job can name its submitting machine.
		if j.PinMachine != "" && j.PinMachine != on {
			return fmt.Errorf("this job runs here on %s, in this checkout as it is (--here), so it can't go to %s: leave --machine out, or give the project a .devcontainer", on, j.PinMachine)
		}
		j.PinMachine = ""
		feats = append(feats, "on:"+on)
	}
	if j.PinMachine != "" {
		feats = append(feats, "on:"+j.PinMachine)
	}
	j.Needs.Features = feats
	return nil
}

// describeNeeds words a job's needs for its wait reason: --here and
// --machine read as what they are, not as features.
func describeNeeds(features []string, here bool) string {
	var parts []string
	for _, f := range features {
		switch {
		case here && strings.HasPrefix(f, "on:"):
			parts = append(parts, "runs here on "+strings.TrimPrefix(f, "on:"))
		case strings.HasPrefix(f, "on:"):
			parts = append(parts, "sent to "+strings.TrimPrefix(f, "on:")+" with --machine")
		default:
			parts = append(parts, "needs "+f)
		}
	}
	return strings.Join(parts, ", ")
}

// refuseNeverRuns says why no machine j could go to can ever run it, or
// "": in a fleet whose only machine is a Mac that can't run VMs, a
// container job waited 45 minutes, and one sent there with --machine
// waited too. Only what never changes counts. A machine that is busy,
// asleep, offline, getting ready or not probed yet may run it later, so
// any such machine, or any that could run it, refuses nothing. A --here
// job runs where it was sent from, so it is never refused here.
func refuseNeverRuns(machines []model.Machine, j model.Job) string {
	if j.Here {
		return ""
	}
	var whys []string
	for _, m := range machines {
		if m.EphemeralJob != "" || (j.PinMachine != "" && !m.HasFeature("on:"+j.PinMachine)) {
			continue
		}
		if len(m.Features) == 0 {
			return "" // not probed yet: it may run anything
		}
		if m.HasFeature("macos-native") && j.Container == nil && j.Needs.Mac() {
			return ""
		}
		why := neverRunsOn(m)
		if why == "" {
			return ""
		}
		whys = append(whys, machineLabelFor(m)+" "+why)
	}
	if len(whys) == 0 {
		return "" // no machine yet, or the pin is refusePin's to refuse
	}
	if j.PinMachine != "" {
		return fmt.Sprintf("%s, so it can never run this job: run it there with --here, or leave --machine out", strings.Join(whys, "; "))
	}
	return fmt.Sprintf("no machine can ever run this job: %s. Run it with --here, or add a machine that can (takt join <host>)", strings.Join(whys, "; "))
}

// neverRunsOn says why m can never run a job shipped to it, whatever
// changes, or "": a Mac that can't start VMs (one that is itself a VM,
// with no nested virtualization) runs only --here jobs.
func neverRunsOn(m model.Machine) string {
	for _, r := range m.Readiness {
		if r.What == model.VMsUnsupportedWhat {
			why, _, _ := strings.Cut(r.Detail, ", so it runs")
			return "can't run VMs (" + why + ")"
		}
	}
	return ""
}

// refusePin says why a job sent to one machine by name (takt run
// --machine) can't go there: no such machine, or one that is not used
// (Run jobs here off), which takes a job by name only from the
// coordinator's machine, where whoever tests it sits.
func refusePin(machines []model.Machine, j model.Job) error {
	if j.PinMachine == "" {
		return nil
	}
	for _, m := range machines {
		if !m.HasFeature("on:" + j.PinMachine) {
			continue
		}
		if m.EphemeralJob != "" {
			return fmt.Errorf("%s is a Windows job's own VM, which runs only that job; ask for --feature windows instead", m.Name)
		}
		if m.Paused() && j.Submitter != "" {
			return fmt.Errorf("%s has jobs off (Run jobs here is off), so it takes a job sent to it with --machine only from the coordinator's machine: run this there, or turn Run jobs here on first (takt machine set %s --jobs on)", m.Name, m.Name)
		}
		return nil
	}
	return fmt.Errorf("no machine named %q; takt status lists them", j.PinMachine)
}

func automaticPlatform(j model.Job) bool {
	n := j.Needs
	return !j.Here && j.Container == nil && j.Isolation == "" && !n.Sandbox() &&
		(n.Windows() || n.Mac()) && !n.NativeWindows() && !slices.Contains(n.Features, "macos-native")
}

// Resolve the boundary before shipping. Keep guest setup in its guest and
// let the scheduler rank machines within the chosen boundary.
func resolvePlatform(j *model.Job, machines []model.Machine, windowsSetup bool) error {
	if !automaticPlatform(*j) {
		return nil
	}
	n := j.Needs
	guest := n.Windows() && n.RequiresWindowsVM(windowsSetup) || slices.Contains(n.Features, "macos-vm")
	if !guest && !n.Metal() {
		candidate := *j
		candidate.Needs.Features = slices.Clone(n.Features)
		candidate.Isolation = "sandbox"
		if err := candidate.ResolveExecution(); err != nil {
			return err
		}
		for _, m := range machines {
			if j.PinMachine != "" && !m.HasFeature("on:"+j.PinMachine) {
				continue
			}
			if available, _ := machineRoute(m, candidate); available != nil && !m.NoGit() {
				*j = candidate
				return nil
			}
		}
	}
	request := *j
	j.Isolation = "isolated"
	if err := j.ResolveExecution(); err != nil {
		return err
	}
	if hasAny(n.Features, "windows-vm", "macos-vm") || len(machines) == 0 {
		return nil
	}
	for _, m := range machines {
		if j.PinMachine != "" && !m.HasFeature("on:"+j.PinMachine) {
			continue
		}
		if n.Windows() && !m.HasFeature("windows-vm") {
			continue
		}
		if n.Mac() && (!m.HasFeature("macos-vm") || hasAny(n.Features, "xcode", "ios-simulator") && !m.HasFeature("macos-vm-xcode")) {
			continue // automatic jobs never wait for a missing macOS image
		}
		if available, route := machineRoute(m, *j); available != nil || route != nil && route.Soon {
			return nil
		}
	}
	if n.Windows() && windowsSetup {
		return errors.New("takt.yml Windows setup requires a ready Windows VM. Check takt capabilities and ask the owner before enabling or downloading a VM")
	}
	if n.Metal() {
		return errors.New("MXC cannot access Metal and no eligible macOS VM is ready. Check takt capabilities and ask the owner before enabling the macOS VM with Xcode (about 71 GB)")
	}
	if why := RefuseImpossible(machines, request); why != "" {
		return errors.New(why)
	}
	if n.Mac() {
		return fmt.Errorf("no eligible Mac with MXC or a ready macOS VM for %s. Check takt capabilities for host tools and MXC first. Ask the owner before enabling the macOS VM with Xcode (about 71 GB)", strings.Join(n.Features, ", "))
	}
	return fmt.Errorf("no eligible Windows MXC sandbox or ready VM for %s. Check takt capabilities and ask the owner before installing tools or enabling VMs", strings.Join(n.Features, ", "))
}
