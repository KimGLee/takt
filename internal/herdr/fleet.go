// Package herdr reconciles a user's Herdr Core machine list with Takt.
package herdr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"regexp"
	"slices"
	"time"
)

var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// A fixed command is also our ownership marker. Never interpret a command
// from hc or substitute arbitrary coordinator data into a shell command.
func via(name string) string {
	return fmt.Sprintf(`ssh -T -o BatchMode=yes -o StrictHostKeyChecking=yes -o ConnectTimeout=8 -o ControlPath=none -o IdentitiesOnly=yes -o HostKeyAlias=%s -o "ProxyCommand=takt connect %s" %s-via-takt`, name, name, name)
}

type machine struct {
	Name   string `json:"name"`
	Target string `json:"target"`
	Via    bool   `json:"via"`
}

type change struct{ action, name string }

func plan(targets map[string]bool, existing []machine) ([]change, error) {
	for name := range targets {
		if !validName.MatchString(name) {
			return nil, fmt.Errorf("invalid fleet machine name %q", name)
		}
	}
	var changes []change
	seen := map[string]bool{}
	for _, m := range existing {
		if m.Name == "" || seen[m.Name] {
			return nil, errors.New("ambiguous hc machine list")
		}
		seen[m.Name] = true
		_, wanted := targets[m.Name]
		owned := validName.MatchString(m.Name) && m.Via && m.Target == via(m.Name)
		if owned && !wanted {
			changes = append(changes, change{"remove", m.Name})
		}
		if wanted && !owned {
			changes = append(changes, change{"conflict", m.Name})
		}
	}
	for _, name := range slices.Sorted(maps.Keys(targets)) {
		if seen[name] {
			continue
		}
		action := "add"
		if !targets[name] {
			action = "offline"
		}
		changes = append(changes, change{action, name})
	}
	return changes, nil
}

func invoke(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "hc", append(args, "--json")...)
	cmd.WaitDelay = time.Second
	data, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		var reply struct{ Error struct{ Message string } }
		if exit, ok := err.(*exec.ExitError); ok && len(data) == 0 {
			data = exit.Stderr
		}
		if json.Unmarshal(data, &reply) == nil && reply.Error.Message != "" {
			return nil, errors.New(reply.Error.Message)
		}
		return nil, fmt.Errorf("hc machine %s: %w", args[1], err)
	}
	return data, nil
}

// Reconcile checks or applies a complete inventory. One unreachable host
// shouldn't block unrelated changes, especially removals.
func Reconcile(ctx context.Context, targets map[string]bool, apply bool) error {
	data, err := invoke(ctx, "machine", "ls")
	if err != nil {
		return err
	}
	var list struct{ Machines []machine }
	if err := json.Unmarshal(data, &list); err != nil || list.Machines == nil {
		return errors.New("unexpected hc machine ls response")
	}
	changes, err := plan(targets, list.Machines)
	if err != nil {
		return err
	}
	var failures []error
	for _, ch := range changes {
		if ctx.Err() != nil {
			return errors.Join(append(failures, ctx.Err())...)
		}
		var problem error
		switch {
		case ch.action == "conflict":
			problem = errors.New("name in use by another Herdr Core entry, left unchanged")
		case ch.action == "offline":
			problem = errors.New("waiting for worker to connect")
		case !apply:
			problem = fmt.Errorf("pending %s", ch.action)
		case ch.action == "remove":
			_, problem = invoke(ctx, "machine", "rm", ch.name)
		default:
			_, problem = invoke(ctx, "machine", "add", "--name", ch.name, "--via", via(ch.name))
		}
		if problem != nil {
			failures = append(failures, fmt.Errorf("%s: %w", ch.name, problem))
		}
	}
	return errors.Join(failures...)
}
