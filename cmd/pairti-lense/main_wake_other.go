//go:build !darwin || (!amd64 && !arm64)

package main

func installWakeReconcile(func()) error { return nil }
