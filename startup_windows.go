//go:build windows

package main

// startup_windows.go — supaya .exe GUI tidak pernah mati diam-diam:
//  1. stdout/stderr proses dialihkan ke dbkuy.log. Jalur error
//     WebView2 Wails (go-webview2 edge.Chromium.errorCallback)
//     menulis "[WebView2 Error] ..." + stack lewat fmt.Printf lalu
//     os.Exit(1); tanpa konsol pesan itu hilang total. Panic runtime
//     yang tidak ter-recover juga menulis ke stderr proses.
//  2. Error fatal ditampilkan sebagai MessageBox Windows asli
//     (user32!MessageBoxW lewat syscall, tanpa dependensi baru).

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	modKernel32      = syscall.NewLazyDLL("kernel32.dll")
	procSetStdHandle = modKernel32.NewProc("SetStdHandle")
	modUser32        = syscall.NewLazyDLL("user32.dll")
	procMessageBoxW  = modUser32.NewProc("MessageBoxW")
)

const (
	stdOutputHandle = ^uintptr(10) // STD_OUTPUT_HANDLE = -11
	stdErrorHandle  = ^uintptr(11) // STD_ERROR_HANDLE  = -12

	mbOK            = 0x00000000
	mbIconError     = 0x00000010
	mbSetForeground = 0x00010000
)

func alihkanStdKeLog(f *os.File) {
	if f == nil {
		return
	}
	h := f.Fd()
	_, _, _ = procSetStdHandle.Call(stdOutputHandle, h)
	_, _, _ = procSetStdHandle.Call(stdErrorHandle, h)
	os.Stdout = f
	os.Stderr = f
}

func tampilkanErrorFatal(judul, pesan string) {
	j, err1 := syscall.UTF16PtrFromString(judul)
	p, err2 := syscall.UTF16PtrFromString(pesan)
	if err1 != nil || err2 != nil {
		return
	}
	_, _, _ = procMessageBoxW.Call(0,
		uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(j)),
		mbOK|mbIconError|mbSetForeground)
}
