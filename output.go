package main

import (
	"fmt"
	"strings"
)

const (
	colorReset   = "\033[0m"
	colorMagenta = "\033[35m"
	colorGreen   = "\033[32m"
	colorCyan    = "\033[36m"
	colorRed     = "\033[1;31m"
)

func PrintResults(results []SearchResult, query string) {
	if len(results) == 0 {
		fmt.Println("没有找到匹配结果。")
		return
	}

	fmt.Printf("找到 %d 个匹配\n\n", len(results))

	for _, r := range results {
		project := r.ProjectPath
		if project == "" {
			project = fmt.Sprintf("project_%d", r.ProjectID)
		}
		if r.Ref != "" {
			project += "@" + r.Ref
		}

		lines := strings.Split(r.Data, "\n")
		for i, line := range lines {
			if strings.Contains(line, query) {
				lineNum := r.Startline + i
				highlighted := strings.ReplaceAll(line, query, colorRed+query+colorReset)
				fmt.Printf("%s%s%s:%s%s%s:%s%d%s:%s\n",
					colorMagenta, project, colorReset,
					colorCyan, r.Path, colorReset,
					colorGreen, lineNum, colorReset,
					highlighted)
			}
		}
	}
}
