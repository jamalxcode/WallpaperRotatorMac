package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const vpnDownload = "https://www.expressvpn.com/vpn-download/vpn-windows"

var (
	vpnDir  = filepath.Join(os.Getenv("ProgramFiles"), "ExpressVPN")
	vpnTool = filepath.Join(vpnDir, "expressvpnctl.exe")
	// vpnOpen starts ExpressVPN if it isn't running; the tool needs it to connect.
	vpnOpen = func() error { return exec.Command(filepath.Join(vpnDir, "expressvpn-client.exe")).Start() }
)

// vpnQuiet keeps the tool from opening a console window.
func vpnQuiet(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

// startVPNMonitor starts the tool's running report; end ends it. The tool is put in a job
// that Windows ends when this app's handle to it closes, so it never outlives the app,
// even after a crash.
func startVPNMonitor() (cmd *exec.Cmd, out io.Reader, end func(), err error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, nil, nil, err
	}
	defer func() {
		if err != nil {
			windows.CloseHandle(job)
		}
	}()
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return nil, nil, nil, err
	}
	cmd = exec.Command(vpnTool, "monitor", "connectionstate")
	vpnQuiet(cmd)
	if out, err = cmd.StdoutPipe(); err != nil {
		return nil, nil, nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, nil, nil, err
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err == nil {
		err = windows.AssignProcessToJobObject(job, h)
		windows.CloseHandle(h)
	}
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, nil, nil, err
	}
	return cmd, out, func() { windows.CloseHandle(job) }, nil
}
