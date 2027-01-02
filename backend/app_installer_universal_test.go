package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestUniversalAppKeys(t *testing.T) {
	b, err := os.ReadFile("apps_catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Apps []AppCatalogItem `json:"apps"`
	}
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Apps) == 0 {
		t.Fatal("empty catalog")
	}
	for _, it := range d.Apps {
		if !appInstallerAvailable(it) {
			t.Errorf("catalog item %s should be installable", it.Key)
		}
		switch {
		case strings.HasPrefix(it.Key, "php") && len(it.Key) == 5:
			if !isUniversalApp(it.Key) {
				t.Errorf("%s should use universal installer", it.Key)
			}
			if phpVersion(it.Key) == "" || phpService(it.Key) != "php"+phpVersion(it.Key)+"-fpm" {
				t.Errorf("bad php version/service for %s", it.Key)
			}
		case it.Key == "php74", it.Key == "phpmyadmin", it.Key == "site-migrate",
			it.Key == "mongodb", it.Key == "sqlserver", it.Key == "tomcat",
			strings.HasPrefix(it.Key, "node"), strings.HasPrefix(it.Key, "python3"),
			strings.HasPrefix(it.Key, "go1"):
			if !isUniversalApp(it.Key) {
				t.Errorf("%s should use universal installer", it.Key)
			}
		}
	}
	if isUniversalApp("nginx") || isUniversalApp("redis") || isUniversalApp("fail2ban") {
		t.Error("simple apt apps should not use universal installer")
	}
}

func TestUniversalHelpers(t *testing.T) {
	if got := phpVersion("php56"); got != "5.6" {
		t.Fatalf("phpVersion(php56)=%s", got)
	}
	if got := phpVersion("php84"); got != "8.4" {
		t.Fatalf("phpVersion(php84)=%s", got)
	}
	if got := universalService("php73"); got != "php7.3-fpm" {
		t.Fatalf("universalService(php73)=%s", got)
	}
	if got := universalService("mongodb"); got != "mongod" {
		t.Fatalf("universalService(mongodb)=%s", got)
	}
	if got := universalService("node24"); got != "" {
		t.Fatalf("universalService(node24)=%s", got)
	}
	if s := randomSecret(16); len(s) != 16 {
		t.Fatalf("randomSecret len=%d", len(s))
	}
}

func TestGeneratedShellSyntax(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash unavailable")
	}
	cmds := []string{
		`curl -fsSL https://nodejs.org/dist/latest-v24.x/SHASUMS256.txt | awk -F'node-v' '/linux-x64\.tar\.gz/{split($2,a," "); print a[1]; exit}'`,
		`curl -fsSL --retry 3 'https://go.dev/dl/?mode=json&include=all' | grep -o '"version": "go1\.25\.[0-9]*"' | grep -o 'go1\.25\.[0-9]*' | sort -V | tail -n1`,
		`curl -fsSL https://dlcdn.apache.org/tomcat/tomcat-9/ | grep -oE 'v9\.0\.[0-9]+/' | sort -V | tail -n1 | tr -d /`,
		`cp -f '/www/server/phpmyadmin/config.sample.inc.php' '/www/server/phpmyadmin/config.inc.php' && sed -i "s|\$cfg\['blowfish_secret'\] = '';|\$cfg['blowfish_secret'] = 'abc';|" '/www/server/phpmyadmin/config.inc.php'`,
		`dpkg-query -W -f='${Package}\n' 'php7.4*' 2>/dev/null`,
	}
	for _, c := range cmds {
		out, err := exec.Command("bash", "-n", "-c", c).CombinedOutput()
		if err != nil {
			t.Errorf("bash syntax error for %q: %v\n%s", c, err, out)
		}
	}
}
