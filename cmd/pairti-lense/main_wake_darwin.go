//go:build darwin && (amd64 || arm64)

package main

import (
	"fmt"

	"github.com/go-webgpu/goffi/ffi"
)

// installWakeReconcile subscribes to NSWorkspaceDidWakeNotification so the
// watcher reconciles open documents and project roots after system sleep.
func installWakeReconcile(onWake func()) error {
	if _, err := ffi.LoadLibrary("/System/Library/Frameworks/AppKit.framework/AppKit"); err != nil {
		return err
	}
	r, err := newMenuRuntime()
	if err != nil {
		return err
	}
	pool := r.send(r.class("NSAutoreleasePool"), "new")
	defer r.send(pool, "drain")

	lib, err := ffi.LoadLibrary("/usr/lib/libobjc.A.dylib")
	if err != nil {
		return err
	}
	allocClass, err := ffi.GetSymbol(lib, "objc_allocateClassPair")
	if err != nil {
		return err
	}
	addMethod, err := ffi.GetSymbol(lib, "class_addMethod")
	if err != nil {
		return err
	}
	registerClass, err := ffi.GetSymbol(lib, "objc_registerClassPair")
	if err != nil {
		return err
	}

	class := r.class("LensWakeObserver")
	if class == 0 {
		class = r.withString("LensWakeObserver", func(name uintptr) uintptr {
			return r.call(allocClass, r.class("NSObject"), name, 0)
		})
		if class == 0 {
			return fmt.Errorf("could not create wake observer class")
		}
		sel := r.withString("onWake:", func(name uintptr) uintptr { return r.call(r.register, name) })
		cb := ffi.NewCallback(func(_, _, _ uintptr) uintptr {
			onWake()
			return 0
		})
		if r.withString("v@:@", func(sig uintptr) uintptr { return r.call(addMethod, class, sel, cb, sig) })&1 == 0 {
			return fmt.Errorf("could not register wake callback")
		}
		r.call(registerClass, class)
	}
	observer := r.send(class, "new")
	ws := r.send(r.class("NSWorkspace"), "sharedWorkspace")
	nc := r.send(ws, "notificationCenter")
	sel := r.withString("onWake:", func(name uintptr) uintptr { return r.call(r.register, name) })
	name := r.nsString("NSWorkspaceDidWakeNotification")
	r.send(nc, "addObserver:selector:name:object:", observer, sel, name, 0)
	return nil
}
