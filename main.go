// Perch is a lightweight native code reader and editor for working alongside
// coding agents.
package main

import (
	"log/slog"
	"os"

	"github.com/egoist/mygo"
	updatenative "github.com/egoist/mygo/plugins/updater/native"

	"github.com/marukolibro/Perch/internal/app"
)

func main() {
	if app.HandleCLIInfo(os.Args[1:], mygo.App.Version(), os.Stdout) {
		return
	}
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.Use(updatenative.Plugin)
	app.EnableUpdater()
	desktop := app.NewDesktop()
	mygo.App.OnOpenFile(desktop.HandleOpenPath)
	mygo.App.OnActivate(desktop.HandleActivate)
	mygo.App.WhenReady(func() {
		desktop.Start(os.Args[1:])
	})
	if err := mygo.App.Run(); err != nil {
		slog.Error("perch stopped", "error", err)
		os.Exit(1)
	}
}
