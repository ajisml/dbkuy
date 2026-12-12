//go:build windows

package main

// cred_windows.go — password MySQL di Windows Credential Manager
// (generic credential "DBKuy/<id koneksi>", PersistLocalMachine).
// Tidak pernah ditulis ke connections.json atau file teks lain.

import "github.com/danieljoos/wincred"

func credTarget(id string) string { return "DBKuy/" + id }

func credSave(id, user, password string) error {
	c := wincred.NewGenericCredential(credTarget(id))
	c.UserName = user
	c.CredentialBlob = []byte(password)
	c.Persist = wincred.PersistLocalMachine
	return c.Write()
}

func credGet(id string) (string, bool) {
	c, err := wincred.GetGenericCredential(credTarget(id))
	if err != nil || c == nil {
		return "", false
	}
	return string(c.CredentialBlob), true
}

func credDelete(id string) {
	if c, err := wincred.GetGenericCredential(credTarget(id)); err == nil && c != nil {
		_ = c.Delete()
	}
}

const credDidukung = true
