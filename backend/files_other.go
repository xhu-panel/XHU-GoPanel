//go:build !linux

package main

import "os"

func fileOwnership(info os.FileInfo) (string, string) {
	return "-", "-"
}
