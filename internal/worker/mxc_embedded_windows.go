//go:build takt_mxc

package worker

import _ "embed"

//go:embed mxcbin/takt_mxc_check.exe
var embeddedCheck []byte

func init() { bundledCheck = embeddedCheck }
