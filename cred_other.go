//go:build !windows

package main

// cred_other.go — di luar Windows password TIDAK disimpan ke disk sama
// sekali (bukan teks biasa); hanya hidup di memori sesi App dan hilang
// saat aplikasi ditutup.

import "errors"

func credSave(id, user, password string) error {
	return errors.New("penyimpanan kredensial sistem hanya ada di Windows")
}

func credGet(id string) (string, bool) { return "", false }

func credDelete(id string) {}

const credDidukung = false
