package main

import (
	"fmt"
	"strings"
)

// errorBrief 提取命令输出中最关键的错误行（E: / error / failed）并附尾部，
// 避免前端只看到「执行失败」却找不到具体原因。
func errorBrief(out string, err error) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	var errLines []string
	for _, line := range lines {
		l := strings.TrimSpace(line)
		low := strings.ToLower(l)
		if l == "" {
			continue
		}
		if strings.HasPrefix(low, "e:") || strings.HasPrefix(low, "error") ||
			strings.Contains(low, "error:") || strings.Contains(low, "failed") ||
			strings.Contains(low, "unable to locate") || strings.Contains(low, "does not have a release file") {
			errLines = append(errLines, l)
		}
	}
	msg := ""
	if len(errLines) > 0 {
		msg = strings.Join(errLines[:minInt(len(errLines), 3)], " | ")
	} else {
		msg = strings.TrimSpace(out)
	}
	if msg == "" && err != nil {
		msg = err.Error()
	}
	if len(msg) > 500 {
		msg = "..." + msg[len(msg)-500:]
	}
	return msg
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func cmdError(cmd string, err error, out string) string {
	return fmt.Sprintf("执行失败（%s）：%s", cmd, errorBrief(out, err))
}

func osReleaseValue(content, key string) string {
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, key+"=") {
			return strings.Trim(strings.TrimPrefix(line, key+"="), "\"'")
		}
	}
	return ""
}

