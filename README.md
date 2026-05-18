# gitlab-search

跨 GitLab 仓库搜索代码内容的命令行工具。为非企业版 GitLab 用户提供全仓库代码搜索能力。

## 功能

- 跨所有可访问仓库搜索代码
- 支持按 Group、项目筛选
- 支持按文件名、扩展名过滤
- 自动降级：优先全局搜索 API，不可用时自动 fallback 到逐项目搜索
- grep 风格彩色终端输出
- 10 并发搜索，适配大量项目

## 安装

```bash
go install github.com/SakuraPuare/gitlab-search@latest
```

或从源码编译：

```bash
git clone https://github.com/SakuraPuare/gitlab-search.git
cd gitlab-search
go build -o gitlab-search .
```

## 使用

```bash
# 搜索所有可访问项目
gitlab-search --url https://gitlab.example.com --token YOUR_TOKEN "搜索关键词"

# 限定 group
gitlab-search --url https://gitlab.example.com --token YOUR_TOKEN --group my-group "keyword"

# 限定项目 + 文件扩展名
gitlab-search --url https://gitlab.example.com --token YOUR_TOKEN --project my/repo --ext go "func main"

# 按文件名过滤
gitlab-search --url https://gitlab.example.com --token YOUR_TOKEN --filename "*.yml" "deploy"
```

## 参数

| 参数 | 说明 |
|------|------|
| `--url` | GitLab 实例地址（必填） |
| `--token` | GitLab Private Token（必填） |
| `--group` | 限定 Group 范围 |
| `--project` | 限定项目，可多次指定 |
| `--filename` | 文件名 glob 过滤 |
| `--ext` | 文件扩展名过滤 |

## 搜索策略

1. 优先尝试全局/Group 搜索 API（`GET /search?scope=blobs`）
2. 如果返回 403/404/400，自动降级到遍历项目逐个调用 `GET /projects/:id/search`

## License

MIT
