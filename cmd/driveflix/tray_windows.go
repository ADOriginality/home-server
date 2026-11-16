//go:build windows

package main

import (
	_ "embed"
	"encoding/binary"
	"time"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
)

//go:embed tray-icon.png
var trayPNG []byte

// icoFromPNG wraps a PNG in an .ico container (Windows tray icons are ICO).
func icoFromPNG(png []byte) []byte {
	out := make([]byte, 22, 22+len(png))
	binary.LittleEndian.PutUint16(out[2:], 1) // type: icon
	binary.LittleEndian.PutUint16(out[4:], 1) // one image
	out[6], out[7] = 64, 64                   // width, height
	binary.LittleEndian.PutUint16(out[10:], 1)
	binary.LittleEndian.PutUint16(out[12:], 32)
	binary.LittleEndian.PutUint32(out[14:], uint32(len(png)))
	binary.LittleEndian.PutUint32(out[18:], 22)
	return append(out, png...)
}

// hasConsole reports whether DriveFlix has a console window to print to
// (it has none when built as a tray app).
func hasConsole() bool {
	h, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow").Call()
	return h != 0
}

// runWithTray shows the tray icon while the server runs, and returns when
// the server stops. It returns false if the tray could not be used.
func runWithTray(serve func() (string, error)) (string, error, bool) {
	var reason string
	var err error
	done := make(chan struct{})
	onReady := func() {
		systray.SetIcon(icoFromPNG(trayPNG))
		systray.SetTitle("DriveFlix")
		systray.SetTooltip("DriveFlix is running")
		open := systray.AddMenuItem("Open DriveFlix", "Open DriveFlix in your browser")
		remoteItem := systray.AddMenuItem("Remote access: off", "Address for watching away from home")
		remoteItem.Disable()
		systray.AddSeparator()
		unplug := systray.AddMenuItem("Safe to unplug", "Stop DriveFlix so the drive can be removed")
		quit := systray.AddMenuItem("Quit", "Stop DriveFlix")

		go func() {
			reason, err = serve()
			systray.Quit()
			close(done)
		}()
		go func() {
			t := time.NewTicker(5 * time.Second)
			defer t.Stop()
			remoteURL := ""
			for {
				select {
				case <-done:
					return
				case <-open.ClickedCh:
					if s := trayState.Load(); s != nil {
						openBrowser(s.localURL)
					}
				case <-remoteItem.ClickedCh:
					if remoteURL != "" {
						openBrowser(remoteURL)
					}
				case <-unplug.ClickedCh:
					requestStop("unplug")
				case <-quit.ClickedCh:
					requestStop("quit")
				case <-t.C:
					s := trayState.Load()
					if s == nil || s.remote == nil {
						continue
					}
					st := s.remote()
					remoteURL = st.PublicURL
					switch {
					case remoteURL != "":
						remoteItem.SetTitle("Remote: " + remoteURL)
						remoteItem.Enable()
					case st.Enabled:
						remoteItem.SetTitle("Remote access: " + st.State)
						remoteItem.Disable()
					default:
						remoteItem.SetTitle("Remote access: off")
						remoteItem.Disable()
					}
				}
			}
		}()
	}
	systray.Run(onReady, func() {})
	select {
	case <-done:
		return reason, err, true
	case <-time.After(15 * time.Second):
		// The tray ended without the server stopping: stop it now.
		requestStop("quit")
		<-done
		return reason, err, true
	}
}
