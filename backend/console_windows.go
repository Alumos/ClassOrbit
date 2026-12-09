//go:build windows

package main

import (
	"bufio"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

var (
	kernel32                  = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleMode        = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode        = kernel32.NewProc("SetConsoleMode")
	procSetConsoleTitleW      = kernel32.NewProc("SetConsoleTitleW")
	procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
)

const (
	enableQuickEditMode = 0x0040
	enableExtendedFlags = 0x0080
)

// prepareConsole turns off QuickEdit: a stray click in the console window
// otherwise freezes every log write and with it the request being served.
func prepareConsole() {
	if title, err := syscall.UTF16PtrFromString("ClassOrbit 服务（关闭此窗口即停止）"); err == nil {
		_, _, _ = procSetConsoleTitleW.Call(uintptr(unsafe.Pointer(title)))
	}
	handle, err := syscall.GetStdHandle(syscall.STD_INPUT_HANDLE)
	if err != nil {
		return
	}
	var mode uint32
	if ok, _, _ := procGetConsoleMode.Call(uintptr(handle), uintptr(unsafe.Pointer(&mode))); ok == 0 {
		return
	}
	_, _, _ = procSetConsoleMode.Call(uintptr(handle), uintptr((mode&^enableQuickEditMode)|enableExtendedFlags))
}

// A double-clicked program is the only process attached to its console; its
// window would vanish before the teacher could read an error message.
func ownsConsole() bool {
	var ids [4]uint32
	count, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids)))
	return count == 1
}

func pauseBeforeExit() {
	if os.Getenv("CLASSORBIT_NO_PAUSE") == "1" || !ownsConsole() {
		return
	}
	fmt.Print("\n按回车键关闭窗口……")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}

func announceServer(listener net.Listener, dataDir string) {
	port := listener.Addr().(*net.TCPAddr).Port
	host, _, _ := net.SplitHostPort(listener.Addr().String())
	fmt.Printf("\nClassOrbit %s 已启动\n", appVersion)
	fmt.Printf("  教师电脑访问：http://127.0.0.1:%d\n", port)
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		for _, address := range lanAddresses() {
			fmt.Printf("  学生访问地址：http://%s:%d\n", address, port)
		}
	} else if ip == nil || !ip.IsLoopback() {
		fmt.Printf("  学生访问地址：http://%s:%d\n", host, port)
	} else {
		fmt.Println("  当前仅本机可访问；如需学生访问，请在 classorbit.env 中设置 LAN_ACCESS=true")
	}
	fmt.Printf("  数据目录：%s\n", dataDir)
	fmt.Print("  关闭此窗口即停止服务\n\n")
	if env("OPEN_BROWSER", "false") == "true" {
		url := fmt.Sprintf("http://127.0.0.1:%d/", port)
		if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start(); err != nil {
			log.Printf("warning: open browser failed: %v", err)
		}
	}
}

func lanAddresses() []string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var addresses []string
	for _, item := range interfaces {
		if item.Flags&net.FlagUp == 0 || item.Flags&net.FlagLoopback != 0 {
			continue
		}
		items, err := item.Addrs()
		if err != nil {
			continue
		}
		for _, address := range items {
			network, ok := address.(*net.IPNet)
			if ok && network.IP.To4() != nil && network.IP.IsPrivate() {
				addresses = append(addresses, network.IP.String())
			}
		}
	}
	return addresses
}
