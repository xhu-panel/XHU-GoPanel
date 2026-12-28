//go:build linux

package main

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"syscall"
)

var (
	filePasswdCache map[string]string
	fileGroupCache  map[string]string
)

func loadIDNames(path string, cache *map[string]string) {
	if *cache != nil {
		return
	}
	m := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		*cache = m
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		parts := strings.Split(sc.Text(), ":")
		if len(parts) >= 3 {
			if id, err := strconv.Atoi(parts[2]); err == nil {
				m[strconv.Itoa(id)] = parts[0]
			}
		}
	}
	*cache = m
}

func fileOwnership(info os.FileInfo) (string, string) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "-", "-"
	}
	loadIDNames("/etc/passwd", &filePasswdCache)
	loadIDNames("/etc/group", &fileGroupCache)
	uid := strconv.FormatUint(uint64(st.Uid), 10)
	gid := strconv.FormatUint(uint64(st.Gid), 10)
	owner := filePasswdCache[uid]
	if owner == "" {
		owner = uid
	}
	group := fileGroupCache[gid]
	if group == "" {
		group = gid
	}
	return owner, group
}
