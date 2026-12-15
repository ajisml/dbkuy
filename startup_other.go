//go:build !windows

package main

// startup_other.go — di luar Windows tidak ada MessageBox asli dan
// stdout/stderr dibiarkan apa adanya (terminal tetap terlihat);
// error fatal tetap tercatat lengkap di dbkuy.log oleh gagalFatal.

import "os"

func alihkanStdKeLog(f *os.File) {}

func tampilkanErrorFatal(judul, pesan string) {}
