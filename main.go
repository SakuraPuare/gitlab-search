package main

import (
	"context"
	"flag"
	"fmt"
	"os"
)

type stringSlice []string

func (s *stringSlice) String() string { return fmt.Sprintf("%v", *s) }
func (s *stringSlice) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func main() {
	var (
		gitlabURL   string
		token       string
		group       string
		projects    stringSlice
		filename    string
		extension   string
		allBranches bool
	)

	flag.StringVar(&gitlabURL, "url", "", "GitLab 实例地址 (必填)")
	flag.StringVar(&token, "token", "", "GitLab Private Token (必填)")
	flag.StringVar(&group, "group", "", "限定 group 范围")
	flag.Var(&projects, "project", "限定项目 (可多次指定)")
	flag.StringVar(&filename, "filename", "", "文件名 glob 过滤")
	flag.StringVar(&extension, "ext", "", "文件扩展名过滤")
	flag.BoolVar(&allBranches, "all-branches", false, "搜索所有分支")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "用法: gitlab-search [选项] <搜索关键词>\n\n")
		fmt.Fprintf(os.Stderr, "跨 GitLab 仓库搜索代码内容。\n\n")
		fmt.Fprintf(os.Stderr, "选项:\n")
		flag.PrintDefaults()
	}

	flag.Parse()

	if gitlabURL == "" || token == "" {
		fmt.Fprintln(os.Stderr, "错误: --url 和 --token 为必填参数")
		flag.Usage()
		os.Exit(1)
	}

	query := flag.Arg(0)
	if query == "" {
		fmt.Fprintln(os.Stderr, "错误: 请提供搜索关键词")
		flag.Usage()
		os.Exit(1)
	}

	ctx := context.Background()
	client := NewGitLabClient(gitlabURL, token)

	client.AllBranches = allBranches
	results, err := client.Search(ctx, query, group, projects, filename, extension)
	if err != nil {
		fmt.Fprintf(os.Stderr, "搜索失败: %v\n", err)
		os.Exit(1)
	}

	PrintResults(results, query)
}
