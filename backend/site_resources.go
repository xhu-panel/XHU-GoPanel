package main

import (
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// 建站资源联动：随站点创建 MySQL 数据库与 FTP 账号。

var siteIdentRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,31}$`)

func siteRandomPassword(n int) string {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	b := make([]byte, n)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b)
}

func provisionSiteDB(site *Site) error {
	if site.DBMode != "create" {
		return nil
	}
	dbName := strings.TrimSpace(site.DBName)
	dbUser := strings.TrimSpace(site.DBUser)
	if dbName == "" {
		dbName = site.Domains[0]
	}
	if dbUser == "" {
		dbUser = dbName
	}
	if !siteIdentRe.MatchString(dbName) {
		return fmt.Errorf("数据库名称需字母开头，最长 32 位，仅含字母数字下划线")
	}
	if !siteIdentRe.MatchString(dbUser) {
		return fmt.Errorf("数据库用户需字母开头，最长 32 位，仅含字母数字下划线")
	}
	if strings.TrimSpace(site.DBPassword) == "" {
		site.DBPassword = siteRandomPassword(16)
	}
	charset := "utf8mb4"
	queries := []string{
		fmt.Sprintf("CREATE DATABASE IF NOT EXISTS %s DEFAULT CHARACTER SET %s", dbQuoteIdent(dbName), dbQuoteIdent(charset)),
		fmt.Sprintf("CREATE USER IF NOT EXISTS %s@'localhost' IDENTIFIED BY %s", dbQuoteIdent(dbUser), dbQuoteStr(site.DBPassword)),
		fmt.Sprintf("CREATE USER IF NOT EXISTS %s@'%%' IDENTIFIED BY %s", dbQuoteIdent(dbUser), dbQuoteStr(site.DBPassword)),
		fmt.Sprintf("GRANT ALL PRIVILEGES ON %s.* TO %s@'localhost'", dbQuoteIdent(dbName), dbQuoteIdent(dbUser)),
		fmt.Sprintf("GRANT ALL PRIVILEGES ON %s.* TO %s@'%%'", dbQuoteIdent(dbName), dbQuoteIdent(dbUser)),
		"FLUSH PRIVILEGES",
	}
	for _, q := range queries {
		if err := dbExec(q); err != nil {
			return fmt.Errorf("创建站点数据库失败: %v", err)
		}
	}
	site.DBName = dbName
	site.DBUser = dbUser
	return nil
}

func provisionSiteFTP(site *Site) error {
	user := strings.TrimSpace(site.FTPUser)
	if user == "" {
		return nil
	}
	if !regexp.MustCompile(`^[a-z][a-z0-9_]{2,31}$`).MatchString(user) {
		return fmt.Errorf("FTP 用户名需小写字母开头，3-32 位，仅含小写字母数字下划线")
	}
	if strings.TrimSpace(site.FTPPassword) == "" {
		site.FTPPassword = siteRandomPassword(14)
	}
	root := site.Root
	if err := exec.Command("id", user).Run(); err != nil {
		if out, err := exec.Command("useradd", "-M", "-d", root, "-s", "/usr/sbin/nologin", user).CombinedOutput(); err != nil {
			return fmt.Errorf("创建 FTP 用户失败: %s", strings.TrimSpace(string(out)))
		}
	}
	cmd := exec.Command("chpasswd")
	cmd.Stdin = strings.NewReader(user + ":" + site.FTPPassword + "\n")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("设置 FTP 密码失败: %s", strings.TrimSpace(string(out)))
	}
	if err := os.MkdirAll(root, 0755); err != nil {
		return err
	}
	_ = exec.Command("chown", "-R", user+":"+user, root).Run()

	// 确保 vsftpd 允许 chroot 目录可写并启动服务
	confPath := "/etc/vsftpd.conf"
	if b, err := os.ReadFile(confPath); err == nil {
		if !strings.Contains(string(b), "allow_writeable_chroot=YES") {
			f, err := os.OpenFile(confPath, os.O_APPEND|os.O_WRONLY, 0644)
			if err == nil {
				_, _ = f.WriteString("\nallow_writeable_chroot=YES\n")
				_ = f.Close()
			}
		}
	}
	if _, err := exec.LookPath("vsftpd"); err == nil {
		_, _ = systemctl("enable", "vsftpd")
		_, _ = systemctl("restart", "vsftpd")
	}
	return nil
}
