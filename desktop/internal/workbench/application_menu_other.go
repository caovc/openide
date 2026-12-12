//go:build !darwin || !cgo || ios || vivahead

package workbench

func (*App) arrangeApplicationMenu() {}
