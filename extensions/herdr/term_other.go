//go:build !windows

package panel

func prepareOutput(int) (func(), error) { return func() {}, nil }
