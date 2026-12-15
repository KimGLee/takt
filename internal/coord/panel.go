package coord

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"

	"takt.now/takt/internal/model"
)

// These actions use the same local-only client socket as machine settings.
// A joined worker never gains dashboard administration through the fleet API.
type panelAction struct {
	Action string `json:"action"`
	Target string `json:"target"`
}

func (c *Client) PanelAction(ctx context.Context, action, target string) error {
	return c.doJSON(ctx, "POST", "/panel-action", panelAction{action, target}, nil)
}

func (c *Coordinator) panelAction(w http.ResponseWriter, r *http.Request) {
	var a panelAction
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&a); err != nil || a.Target == "" {
		http.Error(w, "missing dashboard action or target", http.StatusBadRequest)
		return
	}
	var err error
	switch a.Action {
	case "up", "down":
		err = c.movePanelMachine(a.Target, a.Action)
	case "retry", "dismiss":
		id, e := strconv.ParseInt(a.Target, 10, 64)
		if e != nil || id <= 0 {
			http.Error(w, "invalid event number", http.StatusBadRequest)
			return
		}
		if a.Action == "retry" {
			err = c.retryEvent(id)
		} else {
			err = c.store.DismissEvent(id)
		}
	default:
		http.Error(w, "unknown dashboard action", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	c.triggerTick()
	w.WriteHeader(http.StatusNoContent)
}

func (c *Coordinator) movePanelMachine(name, direction string) error {
	machines, err := c.store.ListMachines()
	if err != nil {
		return err
	}
	machines = slices.DeleteFunc(machines, func(m model.Machine) bool { return m.EphemeralJob != "" })
	model.SortMachines(machines, func(m model.Machine) model.Machine { return m }, c.machineOrder(machines))
	names := make([]string, len(machines))
	for i, m := range machines {
		names[i] = m.Name
	}
	i := slices.Index(names, name)
	j := i + 1
	if direction == "up" {
		j = i - 1
	}
	if i < 0 || j < 0 || j >= len(names) || model.MachineGroup(machines[i].MachineState()) != model.MachineGroup(machines[j].MachineState()) {
		return fmt.Errorf("a machine can only move within its current availability group")
	}
	names[i], names[j] = names[j], names[i]
	_, err = c.SetMachineOrder(names)
	return err
}
