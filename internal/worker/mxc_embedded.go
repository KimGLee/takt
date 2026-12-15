//go:build takt_mxc

package worker

import _ "embed"

//go:embed mxcbin/takt-mxc
var embeddedAdapter []byte

func init() { bundledMXC = embeddedAdapter }
