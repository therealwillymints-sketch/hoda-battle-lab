package main

import (
	"encoding/json"
	"fmt"
	"hoda-battle-lab/desktop/internal/appupdate"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"unsafe"

	webview "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

var user32 = windows.NewLazySystemDLL("user32.dll")

func message(title, body string) {
	t, _ := windows.UTF16PtrFromString(title)
	b, _ := windows.UTF16PtrFromString(body)
	_, _, _ = user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(b)), uintptr(unsafe.Pointer(t)), 0x10)
}
func confirm(title, body string) bool {
	t, _ := windows.UTF16PtrFromString(title)
	b, _ := windows.UTF16PtrFromString(body)
	v, _, _ := user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(b)), uintptr(unsafe.Pointer(t)), 0x24)
	return v == 6
}
func windowSize() (uint, uint) {
	x, _, _ := user32.NewProc("GetSystemMetrics").Call(0)
	y, _, _ := user32.NewProc("GetSystemMetrics").Call(1)
	if x == 0 || y == 0 {
		return 1160, 780
	}
	return min(uint(x)*9/10, 1440), min(uint(y)*85/100, 960)
}
func run() error {
	home, err := homePath()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(home, 0700); err != nil {
		return err
	}
	logfile, err := os.OpenFile(filepath.Join(home, "desktop.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer logfile.Close()
	log.SetOutput(logfile)
	v, err := webviewloader.GetInstalledVersion()
	if err != nil || v == "" {
		return fmt.Errorf("Microsoft Edge WebView2 Runtime is required to display the desktop window. Install it from https://developer.microsoft.com/microsoft-edge/webview2/ and relaunch. (%v)", err)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	engine := filepath.Join(filepath.Dir(exe), "BattleLab-Engine.exe")
	p, address, err := startEngine(engine, home, logfile)
	if err != nil {
		return err
	}
	defer p.stop()
	w, h := windowSize()
	view := webview.NewWithOptions(webview.WebViewOptions{
		Debug: false, AutoFocus: true, DataPath: filepath.Join(home, "WebView2"),
		WindowOptions: webview.WindowOptions{Title: "HoDA Battle Lab • Desktop", Width: w, Height: h, Center: true, IconId: 1},
	})
	if view == nil {
		return fmt.Errorf("WebView2 could not create the desktop window. See %s", filepath.Join(home, "desktop.log"))
	}
	view.SetSize(760, 520, webview.HintMin)
	var pending string
	var checking atomic.Bool
	windowFinished := make(chan struct{})
	dispatch := func(available, busy bool, msg string) {
		j, _ := json.Marshal(map[string]any{"available": available, "busy": busy, "message": msg})
		select {
		case <-windowFinished:
			return
		default:
		}
		view.Dispatch(func() {
			view.Eval("window.dispatchEvent(new CustomEvent('lab-app-update',{detail:" + string(j) + "}))")
		})
	}
	if err := view.Bind("labCheckAppUpdate", func() {
		if !checking.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer checking.Store(false)
			dispatch(false, true, "Checking application updates…")
			client := appupdate.New()
			m, e := client.Check()
			if e != nil {
				dispatch(false, false, "Update check failed: "+e.Error())
				return
			}
			if !appupdate.Newer(m.Version, appupdate.Current) {
				dispatch(false, false, "Battle Lab "+appupdate.Current+" is up to date.")
				return
			}
			dispatch(true, true, "Version "+m.Version+" is available.")
			if !confirm("HoDA Battle Lab update", "Install version "+m.Version+"?\n\n"+m.Notes+"\n\nBattle Lab will save its checkpoint, close, update and reopen.") {
				dispatch(true, false, "")
				return
			}
			dispatch(true, true, "Downloading and verifying update…")
			stage, e := appupdate.Prepare(client, m, filepath.Dir(exe), exe)
			if e != nil {
				dispatch(true, false, "Update failed: "+e.Error())
				return
			}
			select {
			case <-windowFinished:
				_ = os.RemoveAll(stage)
				return
			default:
			}
			view.Dispatch(func() { pending = stage; view.Terminate() })
		}()
	}); err != nil {
		return err
	}
	view.Navigate(address)
	// A silent launch check only marks an available update; installation always needs approval.
	go func() {
		m, e := appupdate.New().Check()
		if e == nil && appupdate.Newer(m.Version, appupdate.Current) && !checking.Load() {
			dispatch(true, false, "")
		}
	}()
	go func() {
		select {
		case <-p.done:
			view.Dispatch(func() { view.Destroy() })
		case <-windowFinished:
		}
	}()
	view.Run()
	close(windowFinished)
	if err := p.stop(); err != nil {
		return err
	}
	if pending != "" {
		cmd := exec.Command(filepath.Join(pending, "helper.exe"), "--apply-update", strconv.Itoa(os.Getpid()))
		hideChild(cmd)
		if e := cmd.Start(); e != nil {
			return e
		}
		_ = cmd.Process.Release()
	}
	return nil
}
func applyUpdate() error {
	if len(os.Args) != 3 {
		return fmt.Errorf("invalid update command")
	}
	pid, e := strconv.ParseUint(os.Args[2], 10, 32)
	if e != nil {
		return e
	}
	parent, e := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if e == nil {
		defer windows.CloseHandle(parent)
		status, e := windows.WaitForSingleObject(parent, 120000)
		if e != nil || status != windows.WAIT_OBJECT_0 {
			return fmt.Errorf("the old application did not close")
		}
	} else if e != windows.ERROR_INVALID_PARAMETER {
		return e
	}
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	stage := filepath.Dir(exe)
	backup, e := appupdate.Apply(stage)
	if e != nil {
		return fmt.Errorf("update failed; rollback attempted, backup %s: %w", backup, e)
	}
	// Preserve the old binaries in the backup and all local data.
	cmd := exec.Command(filepath.Join(filepath.Dir(stage), "BattleLab.exe"))
	cmd.Dir = filepath.Dir(stage)
	if e = cmd.Start(); e != nil {
		return e
	}
	return cmd.Process.Release()
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "--apply-update" {
		if e := applyUpdate(); e != nil {
			message("HoDA Battle Lab update", e.Error())
		}
		return
	}
	if err := run(); err != nil {
		message("HoDA Battle Lab", err.Error())
	}
}
