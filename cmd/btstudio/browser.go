package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// openAppWindow launches Edge/Chrome/Chromium in frameless --app mode (matching IronHost desktop),
// falling back to the OS default browser if no Chromium browser is found.
func openAppWindow(url string) {
	args := []string{"--app=" + url, "--window-size=1380,880"}
	if runtime.GOOS == "windows" {
		candidates := []string{
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("LocalAppData"), "Google", "Chrome", "Application", "chrome.exe"),
		}
		for _, bin := range candidates {
			if _, err := os.Stat(bin); err == nil {
				_ = exec.Command(bin, args...).Start()
				return
			}
		}
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
		return
	}

	// Ubuntu / Linux
	for _, bin := range []string{"google-chrome", "chromium", "chromium-browser", "microsoft-edge"} {
		if path, err := exec.LookPath(bin); err == nil {
			_ = exec.Command(path, args...).Start()
			return
		}
	}
	_ = exec.Command("xdg-open", url).Start()
}
