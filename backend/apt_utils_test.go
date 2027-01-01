package main

import (
	"errors"
	"strings"
	"testing"
)

func TestErrorBrief(t *testing.T) {
	out := `Hit:1 http://deb.debian.org/debian bullseye InRelease
Err:2 http://security.debian.org bullseye/updates Release
  404 Not Found
E: The repository 'http://security.debian.org bullseye/updates Release' does not have a Release file.
E: Some index files failed to download.`
	got := errorBrief(out, errors.New("exit status 100"))
	if !strings.Contains(got, "does not have a Release file") {
		t.Fatalf("missing key apt error line: %s", got)
	}
	if len(got) > 500 {
		t.Fatalf("too long: %d", len(got))
	}
}

func TestErrorBriefEmptyOutput(t *testing.T) {
	got := errorBrief("", errors.New("context deadline exceeded"))
	if got != "context deadline exceeded" {
		t.Fatalf("unexpected: %s", got)
	}
}

func TestOSReleaseValue(t *testing.T) {
	info := "ID=debian\nVERSION_ID=\"11\"\nVERSION_CODENAME=bullseye\nPRETTY_NAME=\"Debian GNU/Linux 11 (bullseye)\"\n"
	if got := osReleaseValue(info, "VERSION_CODENAME"); got != "bullseye" {
		t.Fatalf("codename=%q", got)
	}
	if got := osReleaseValue(info, "PRETTY_NAME"); got != "Debian GNU/Linux 11 (bullseye)" {
		t.Fatalf("pretty=%q", got)
	}
	if got := osReleaseValue(info, "MISSING"); got != "" {
		t.Fatalf("missing=%q", got)
	}
}
