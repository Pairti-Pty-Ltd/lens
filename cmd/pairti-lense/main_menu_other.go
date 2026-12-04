//go:build !darwin

package main

func bindMenuItems([]menuCommand, func() bool) (func(), error) { return func() {}, nil }
