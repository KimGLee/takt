package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"takt.now/takt/internal/coord"
	"takt.now/takt/internal/worker"
)

type connectOptions struct {
	enable, disable, allow, revoke, list *bool
}

func defineConnectFlags(fs *flag.FlagSet) connectOptions {
	return connectOptions{
		enable:  fs.Bool("enable", false, "Let this machine accept SSH connections through Takt"),
		disable: fs.Bool("disable", false, "Stop this machine accepting SSH connections through Takt"),
		allow:   fs.Bool("allow", false, "Allow SOURCE to reach TARGET, from the coordinator only"),
		revoke:  fs.Bool("revoke", false, "Remove SSH access from SOURCE to TARGET and close its open streams"),
		list:    fs.Bool("list", false, "List allowed machine pairs, from the coordinator only"),
	}
}

func runConnect(stateDir string, args []string) {
	fs := newFlags("connect")
	o := defineConnectFlags(fs)
	parseFlags("connect", fs, args)
	modes := 0
	for _, mode := range []*bool{o.enable, o.disable, o.allow, o.revoke, o.list} {
		if *mode {
			modes++
		}
	}
	if modes > 1 {
		fatal(usageErr("connect", "use one SSH access option at a time"))
	}
	if *o.enable || *o.disable {
		noArgs("connect", fs.Args())
		if err := worker.SetSSHAccess(*o.enable); err != nil {
			fatal(err)
		}
		if *o.enable {
			fmt.Println("takt: this machine accepts SSH connections allowed by the coordinator")
		} else {
			fmt.Println("takt: SSH through Takt is disabled on this machine")
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	client := coord.NewClient(stateDir)
	switch {
	case *o.allow || *o.revoke:
		if fs.NArg() != 2 {
			fatal(usageErr("connect", "give the source and target machine names"))
		}
		if err := client.SetSSHAccess(ctx, fs.Arg(0), fs.Arg(1), *o.allow); err != nil {
			fatal(err)
		}
	case *o.list:
		noArgs("connect", fs.Args())
		grants, err := client.ListSSHAccess(ctx)
		if err != nil {
			fatal(err)
		}
		for _, grant := range grants {
			fmt.Println(grant.Source, grant.Target)
		}
	default:
		target := oneArg("connect", fs.Args(), "name the target machine")
		if err := client.ConnectSSH(ctx, target, os.Stdin, os.Stdout); err != nil {
			fatal(err)
		}
	}
}
