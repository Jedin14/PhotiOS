//go:build !cli

package main

import (
	"embed"
	"fmt"
	"log"
	"os"
	"strings"

	"app/core"
	"app/internal/cli"
	"app/internal/gui"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

var title = "PhotiOS (Google Photos for iOS) — Unlimited Storage"

func main() {
	// Run the CLI when the arguments name one of its commands; otherwise start the GUI.
	if cli.IsCLIInvocation(os.Args[1:]) {
		os.Exit(cli.Run(os.Args[1:], cli.Info{
			ExecutableName: "PhotiOS",
			HasGUI:         true,
			Version:        getAppVersion(),
		}))
	}

	runGUI()
}

func runGUI() {
	normalizeFrontendDevServerURL()

	configManager := &core.ConfigManager{}

	// Created before the app so that the asset server can use it, and given the
	// app's event emitter as soon as there is one.
	var wailsApp *application.App
	iphoneService := core.NewIPhoneService(configManager, func(name string, data any) {
		wailsApp.Event.Emit(name, data)
	})

	wailsApp = application.New(application.Options{
		Name:        "com.photios.app",
		Description: "PhotiOS (Google Photos for iOS) - Unlimited Storage",
		Services: []application.Service{
			application.NewService(configManager),
			application.NewService(iphoneService),
		},
		Assets: application.AssetOptions{
			Handler:    application.BundledAssetFileServer(assets),
			Middleware: iphoneService.MediaMiddleware,
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	window := wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:               title,
		Frameless:           false,
		Width:               480,
		Height:              700,
		EnableFileDrop:      true,
		DisableResize:       false,
		MaximiseButtonState: application.ButtonDisabled,
		BackgroundType:      application.BackgroundTypeTranslucent,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 0,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		URL: "/",
	})

	uploadManager := core.NewUploadManager(gui.NewWailsReporter(wailsApp), wailsApp.Logger)

	// Watch for phones being plugged in
	iphoneService.StartDetection(wailsApp.Logger)

	// Listen for upload cancel event
	wailsApp.Event.On("uploadCancel", func(e *application.CustomEvent) {
		uploadManager.Cancel()
	})

	// Listen for phone upload request
	wailsApp.Event.On("startPhoneUpload", func(e *application.CustomEvent) {
		data, ok := e.Data.(core.StartUploadEvent)
		if !ok {
			wailsApp.Logger.Error("startPhoneUpload: unexpected data type", "type", fmt.Sprintf("%T", e.Data))
			return
		}
		paths, missing := iphoneService.UploadPaths(data.Files)
		start := len(paths) > 0 && !uploadManager.IsRunning()
		wailsApp.Logger.Info("Starting phone upload", "fileCount", len(paths), "missing", missing, "start", start)
		if !start || missing > 0 {
			wailsApp.Event.Emit("phone-upload-problem", core.PhoneUploadProblem{Started: start, Missing: missing})
		}
		if start {
			uploadManager.Upload(paths, configManager.SessionUploadOptions())
		}
	})

	window.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		paths := event.Context().DroppedFiles()
		dropTarget := event.Context().DropTargetDetails()

		var dropZone string
		if dropTarget != nil {
			dropZone = dropTarget.Attributes["data-drop-zone"]
			wailsApp.Logger.Info("Drop target detected",
				"dropZone", dropZone,
				"elementID", dropTarget.ElementID)
		}

		// Emit event to frontend with drop details
		wailsApp.Event.Emit("files-dropped", core.FilesDroppedEvent{
			Files:    paths,
			DropZone: dropZone,
		})
	})

	// Listen for upload request from frontend (after drop zone is determined)
	wailsApp.Event.On("startUpload", func(e *application.CustomEvent) {
		if data, ok := e.Data.(core.StartUploadEvent); ok {
			wailsApp.Logger.Info("Starting upload", "fileCount", len(data.Files))
			uploadManager.Upload(data.Files, configManager.SessionUploadOptions())
		} else {
			wailsApp.Logger.Error("startUpload: unexpected data type", "type", fmt.Sprintf("%T", e.Data))
		}
	})

	err := wailsApp.Run()
	if err != nil {
		iphoneService.StopDetection()
		log.Fatal(err)
	}
	iphoneService.StopDetection()
}

func normalizeFrontendDevServerURL() {
	const envName = "FRONTEND_DEVSERVER_URL"

	value := os.Getenv(envName)
	value = strings.Replace(value, "http://localhost:", "http://127.0.0.1:", 1)
	value = strings.Replace(value, "https://localhost:", "https://127.0.0.1:", 1)
	if value != os.Getenv(envName) {
		_ = os.Setenv(envName, value)
	}
}
