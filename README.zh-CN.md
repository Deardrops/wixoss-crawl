# wixoss-crawl

这是一个用于从 WIXOSS 官方数据库并发爬取卡牌数据和图片的 Go 语言爬虫。

## 功能

- 抓取完整的卡牌元数据（ID、编号、名称、稀有度、类型、颜色、等级、费用、攻击力、技能、FAQ 等）。
- 下载高质量卡牌图片，并按卡包代码自动组织文件夹。
- 支持页面抓取和图片下载的并发工作协程。
- 支持通过信号处理（Ctrl+C）进行优雅关机。
- 设置了频率限制，对官方服务器友好。
- 将数据导出为结构化的 JSON 文件。

## 安装

确保已安装 [Go](https://go.dev/) 环境。

```bash
git clone https://github.com/Deardrops/wixoss-crawl.git
cd wixoss-crawl
go mod download
```

## 使用说明

编译程序：

```bash
make build
```

使用默认参数运行爬虫：

```bash
./wixoss-crawl
```

### 命令行参数

| 参数 | 描述 | 默认值 |
|------|-------------|---------|
| `-start` | 起始卡牌 ID | `1` |
| `-end` | 结束卡牌 ID | `10500` |
| `-output` | JSON 和图片输出目录 | `output` |
| `-workers` | 并发页面抓取工作协程数 | `5` |
| `-image-workers` | 并发图片下载工作协程数 | `3` |
| `-delay` | 每个工作协程之间的请求延迟 | `500ms` |
| `-max-not-found` | 连续 N 次未找到结果后停止 | `200` |
| `-no-images` | 跳过图片下载 | `false` |
| `-verbose` | 详细日志 | `false` |

爬取特定范围卡牌并增加并发数的示例：

```bash
./wixoss-crawl -start 1 -end 1000 -workers 10 -image-workers 5 -verbose
```

## Makefile 命令

- `make build`: 编译程序。
- `make run`: 编译并按默认设置运行。
- `make clean`: 清理编译出的二进制文件和输出目录。
- `make help`: 显示帮助信息。

## 输出结构

```text
output/
├── cards.json          # JSON 格式的所有卡牌数据
└── images/             # 按卡包代码分类的卡牌图片
    ├── WD01/
    │   └── WD01-001.jpg
    └── ...
```

## 许可证

本项目基于 MIT 许可证开源。详情请参阅 [LICENSE](LICENSE) 文件。

## 免责声明

本工具仅用于学习和研究目的。请尊重官方数据库的服务条款，避免过度爬取导致服务器负载问题。
