# wixoss-crawl

A concurrent web crawler for WIXOSS card data and images from the official database.

## Features

- Scrapes comprehensive card metadata (ID, No, Name, Rarity, Type, Color, Level, Cost, Power, Skills, FAQ, etc.).
- Downloads high-quality card images and organizes them into folders.
- Supports concurrent workers for both page scraping and image downloading.
- Graceful shutdown with signal handling (Ctrl+C).
- Rate limiting to be polite to the official server.
- Exports data to a structured JSON file.

## Installation

Ensure you have [Go](https://go.dev/) installed.

```bash
git clone https://github.com/Deardrops/wixoss-crawl.git
cd wixoss-crawl
go mod download
```

## Usage

Build the binary:

```bash
make build
```

Run the crawler with default parameters:

```bash
./wixoss-crawl
```

### Command Line Flags

| Flag | Description | Default |
|------|-------------|---------|
| `-start` | Starting card ID | `1` |
| `-end` | Ending card ID | `10500` |
| `-output` | Output directory for JSON and images | `output` |
| `-workers` | Number of concurrent page crawl workers | `5` |
| `-image-workers` | Number of concurrent image download workers | `3` |
| `-delay` | Delay between requests per worker | `500ms` |
| `-max-not-found` | Stop after N consecutive not-found results | `200` |
| `-no-images` | Skip image downloading | `false` |
| `-verbose` | Verbose logging | `false` |

Example of crawling a specific range with more workers:

```bash
./wixoss-crawl -start 1 -end 1000 -workers 10 -image-workers 5 -verbose
```

## Makefile Targets

- `make build`: Compile the program.
- `make run`: Build and run with default settings.
- `make clean`: Remove the binary and output folder.
- `make help`: Show help message.

## Output Structure

```text
output/
├── cards.json          # All card data in JSON format
└── images/             # Card images organized by set code
    ├── WD01/
    │   └── WD01-001.jpg
    └── ...
```

## License

This project is licensed under the MIT License. See the [LICENSE](LICENSE) file for details.

## Disclaimer

This tool is for educational purposes only. Please respect the official database's terms of service and avoid aggressive crawling that might cause server issues.
