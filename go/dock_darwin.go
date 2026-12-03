//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>
static void hideDock() { [NSApplication sharedApplication]; [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory]; }
*/
import "C"

// hideDockIcon keeps hidden test runs out of the Dock and out of the user's way (macOS only).
func hideDockIcon() { C.hideDock() }
