//go:build darwin && cgo && !ios && !vivahead

// Package macmenu places the workbench's existing commands in the standard
// macOS application menu. Viva owns every command's target and action.
package macmenu

/*
#cgo LDFLAGS: -framework AppKit
#include <stdlib.h>
void openide_arrange_menu(const char *, const char *, const char *, const char *, const char *, const char *);
*/
import "C"
import "unsafe"

// Arrange runs immediately after installing the localized menus on the main
// thread. The labels come from the same catalog as the workbench commands.
func Arrange(file, help, about, updates, settings, services string) {
	var names [6]*C.char
	for i, label := range [...]string{file, help, about, updates, settings, services} {
		names[i] = C.CString(label)
		defer C.free(unsafe.Pointer(names[i]))
	}
	C.openide_arrange_menu(names[0], names[1], names[2], names[3], names[4], names[5])
}
