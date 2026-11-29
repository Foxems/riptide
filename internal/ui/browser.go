package ui

import (
	"fmt"
	"os/exec"
	"runtime"

	"github.com/Foxemsx/riptide/internal/update"
)

func allowedLink(s string) bool { return update.IsProjectURL(s) || s == aboutBMCURL }

type browserDone struct {
	owner any
	err   error
}

// Called in a Tea command, not on the UI thread.
func openURL(url string) error {
	if !allowedLink(url) {
		return fmt.Errorf("invalid project link")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Run()
}
