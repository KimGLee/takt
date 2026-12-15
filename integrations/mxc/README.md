# Optional MXC sandbox

Takt stays in Go. Build the adapter separately in a trusted checkout of MXC
with the v1 SDK. From that checkout, with TAKT_SOURCE set to the Takt repository,
run the following commands.

```sh
cp "$TAKT_SOURCE/integrations/mxc/takt_mxc.rs" mxc-sdk/examples/
cargo build --locked --release -p mxc-sdk --example takt_mxc
target/release/examples/takt_mxc --probe
```

Install the executable outside any job checkout. Set the worker service's
`TAKT_MXC` to its absolute path and restart the worker. Keep the executable
and its parent directories under administrator control. Leave
`TAKT_LINUX_NATIVE` unset for sandbox-only Linux execution. Check
`takt capabilities`, then try `takt run --isolation sandbox -- git status`
in a Git repository.

The worker expects `takt-mxc-v1` from the probe. It checks access to a
writable workspace, a sentinel outside it and a host loopback listener.
The worker repeats the probe before dispatch. It passes a single JSON request
on stdin with the version, job root, working directory, read-only Git object
directories, command, timeout in seconds and explicit environment. Job output
streams to stdout and stderr. The adapter returns the guest exit code or 124
on timeout.

This is experimental. The probe checks specific operations. It cannot certify
every platform's isolation. The policy asks MXC to deny network access and
allows platform tools and the job's Git objects to be read. Use preinstalled
tools and offline dependencies. Linux checkout, cancellation, Git and systemd
memory tests run with TAKT_MXC configured in the worker test environment.
macOS and Windows still require native runtime validation before rollout.
