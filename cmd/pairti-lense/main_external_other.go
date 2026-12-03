//go:build !darwin && !js

package main

type documentRouter struct{}

func newDocumentRouter(string, string, func()) (*documentRouter, error) { return nil, nil }
func (*documentRouter) close()                                          {}
func (*documentRouter) update(*shell)                                   {}
