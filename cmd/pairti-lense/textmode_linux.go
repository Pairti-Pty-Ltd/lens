//go:build linux && !js

package main

import "os"

// preferLinuxTextMode works around blank windows on Linux: with the default
// GPU text paths the Vulkan and GL swapchains stay black under Mesa llvmpipe.
// GoGPU's aliased text mode draws correctly. An explicit GOGPU_TEXT_MODE wins.
func preferLinuxTextMode() {
	if os.Getenv("GOGPU_TEXT_MODE") == "" {
		_ = os.Setenv("GOGPU_TEXT_MODE", "aliased")
	}
}
