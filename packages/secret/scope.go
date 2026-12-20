//go:build !linux || !goexperiment.runtimesecret

package secret

func sensitive(f func()) { f() }
