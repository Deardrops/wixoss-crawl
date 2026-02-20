package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// Card represents a single WIXOSS card with all its metadata.
type Card struct {
	CardID    int       `json:"card_id"`
	CardNo    string    `json:"card_no"`
	Name      string    `json:"name"`
	Reading   string    `json:"reading,omitempty"`
	Rarity    string    `json:"rarity"`
	ImageURL  string    `json:"image_url,omitempty"`
	ImageFile string    `json:"image_file,omitempty"`
	Illust    string    `json:"illust,omitempty"`
	CardType  string    `json:"card_type"`  // カード種類
	Type      string    `json:"type"`       // カードタイプ
	Color     string    `json:"color"`      // 色
	Level     string    `json:"level"`      // レベル
	GrowCost  string    `json:"grow_cost"`  // グロウコスト
	Cost      string    `json:"cost"`       // コスト
	Limit     string    `json:"limit"`      // リミット
	Power     string    `json:"power"`      // パワー
	Format    []string  `json:"format,omitempty"` // フォーマット
	Story     string    `json:"story,omitempty"`  // ストーリー
	// These fields vary by card type
	Team          string `json:"team,omitempty"`           // チーム
	Coin          string `json:"coin,omitempty"`           // コイン
	Limitation    string `json:"limitation,omitempty"`     // 限定条件
	Guard         string `json:"guard,omitempty"`          // ガード
	UseTiming     string `json:"use_timing,omitempty"`     // 使用タイミング
	Skills        []string `json:"skills,omitempty"`       // 能力テキスト
	FlavorText    string `json:"flavor_text,omitempty"`    // フレーバーテキスト
	FAQs          []FAQ  `json:"faqs,omitempty"`           // FAQ
	CrawledAt     string `json:"crawled_at"`
}

// FAQ represents a single FAQ entry for a card.
type FAQ struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// CrawlResult holds all crawled cards.
type CrawlResult struct {
	CrawledAt  string `json:"crawled_at"`
	TotalCards int    `json:"total_cards"`
	Cards      []Card `json:"cards"`
}

// Crawler handles the crawling process.
type Crawler struct {
	client       *http.Client
	baseURL      string
	outputDir    string
	imageDir     string
	startID      int
	endID        int
	workers      int
	imageWorkers int
	delay        time.Duration
	maxNotFound  int // stop after N consecutive not-found
	noImages     bool
	verbose      bool

	// stats
	found    atomic.Int64
	notFound atomic.Int64
	errors   atomic.Int64
}

func NewCrawler(opts CrawlerOpts) *Crawler {
	transport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 10,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   30 * time.Second,
	}

	imageDir := filepath.Join(opts.OutputDir, "images")

	return &Crawler{
		client:       client,
		baseURL:      "https://www.takaratomy.co.jp/products/wixoss/card/card_detail.php",
		outputDir:    opts.OutputDir,
		imageDir:     imageDir,
		startID:      opts.StartID,
		endID:        opts.EndID,
		workers:      opts.Workers,
		imageWorkers: opts.ImageWorkers,
		delay:        opts.Delay,
		maxNotFound:  opts.MaxNotFound,
		noImages:     opts.NoImages,
		verbose:      opts.Verbose,
	}
}

type CrawlerOpts struct {
	OutputDir    string
	StartID      int
	EndID        int
	Workers      int
	ImageWorkers int
	Delay        time.Duration
	MaxNotFound  int
	NoImages     bool
	Verbose      bool
}

// fetchPage fetches a single card detail page and returns the goquery document.
func (c *Crawler) fetchPage(ctx context.Context, cardID int) (*goquery.Document, error) {
	url := fmt.Sprintf("%s?card_id=%d", c.baseURL, cardID)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; WixossCrawler/1.0)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "ja,en;q=0.9")

	var resp *http.Response
	for attempt := 0; attempt < 3; attempt++ {
		resp, err = c.client.Do(req)
		if err == nil {
			break
		}
		if attempt < 2 {
			backoff := time.Duration(1<<uint(attempt)) * time.Second
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d for %s", resp.StatusCode, url)
	}

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("parse HTML: %w", err)
	}

	return doc, nil
}

// parseCard extracts card data from a goquery document.
func (c *Crawler) parseCard(doc *goquery.Document, cardID int) (*Card, bool) {
	cardNum := strings.TrimSpace(doc.Find(".cardNum").Text())
	if cardNum == "Not Found" || cardNum == "" {
		return nil, false
	}

	card := &Card{
		CardID:    cardID,
		CardNo:    cardNum,
		CrawledAt: time.Now().UTC().Format(time.RFC3339),
	}

	// Card name and reading
	nameEl := doc.Find(".cardName")
	// The name is the text content before the <span>, the reading is inside <span>
	nameHTML, _ := nameEl.Html()
	parts := strings.SplitN(nameHTML, "<br", 2)
	if len(parts) > 0 {
		// Parse the name part - strip HTML tags
		namePart := parts[0]
		namePart = stripHTML(namePart)
		card.Name = strings.TrimSpace(namePart)
	}
	readingSpan := nameEl.Find("span").Text()
	readingSpan = strings.TrimSpace(readingSpan)
	// Remove the ＜ and ＞ brackets
	readingSpan = strings.TrimPrefix(readingSpan, "＜")
	readingSpan = strings.TrimSuffix(readingSpan, "＞")
	card.Reading = readingSpan

	// Rarity
	card.Rarity = strings.TrimSpace(doc.Find(".cardRarity").Text())

	// Image URL
	imgSrc, exists := doc.Find(".cardImg img").Attr("src")
	if exists && imgSrc != "" {
		card.ImageURL = imgSrc
	}

	// Illustrator
	illustEl := doc.Find(".cardImg p span")
	if illustEl.Length() > 0 {
		illust := strings.TrimSpace(illustEl.Text())
		if illust != "-" {
			card.Illust = illust
		}
	}

	// Parse dt/dd pairs from .cardData dl
	doc.Find(".cardData dl").Each(func(i int, dl *goquery.Selection) {
		dl.Find("dt").Each(func(j int, dt *goquery.Selection) {
			label := strings.TrimSpace(dt.Text())
			dd := dt.Next()
			if dd.Length() == 0 {
				return
			}

			// Get text value (strip HTML for icons in format field)
			value := strings.TrimSpace(dd.Text())
			if value == "-" {
				value = ""
			}

			// Get HTML for format field (contains img tags)
			ddHTML, _ := dd.Html()

			switch label {
			case "カード種類":
				card.CardType = value
			case "カードタイプ":
				card.Type = value
			case "色":
				card.Color = value
			case "レベル":
				card.Level = value
			case "グロウコスト":
				if value != "" {
					// Normalize line breaks
					card.GrowCost = normalizeText(value)
				}
			case "コスト":
				if value != "" {
					card.Cost = normalizeText(value)
				}
			case "リミット":
				card.Limit = value
			case "パワー":
				card.Power = value
			case "チーム":
				card.Team = value
			case "コイン":
				card.Coin = value
			case "限定条件":
				card.Limitation = value
			case "ガード":
				card.Guard = value
			case "使用タイミング":
				card.UseTiming = value
			case "フォーマット":
				card.Format = parseFormat(ddHTML)
			case "ストーリー":
				if value != "" {
					card.Story = value
				}
			}
		})
	})

	// Skills - there can be multiple .cardSkill divs
	doc.Find(".cardSkill").Each(func(i int, sel *goquery.Selection) {
		skillHTML, _ := sel.Html()
		skillText := parseSkillText(skillHTML)
		skillText = strings.TrimSpace(skillText)
		if skillText != "" {
			card.Skills = append(card.Skills, skillText)
		}
	})

	// Flavor text
	flavorText := strings.TrimSpace(doc.Find(".cardText.mb20").Text())
	if flavorText != "" {
		card.FlavorText = flavorText
	}

	// FAQs
	doc.Find(".cardFaq dl").Each(func(i int, faqDl *goquery.Selection) {
		faqDl.Find("dt").Each(func(j int, dt *goquery.Selection) {
			question := strings.TrimSpace(dt.Text())
			dd := dt.Next()
			answer := strings.TrimSpace(dd.Text())
			if question != "" && answer != "" {
				card.FAQs = append(card.FAQs, FAQ{
					Question: normalizeWhitespace(question),
					Answer:   normalizeWhitespace(answer),
				})
			}
		})
	})

	return card, true
}

// parseFormat extracts format icon alt texts from HTML.
func parseFormat(html string) []string {
	reader := strings.NewReader(html)
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return nil
	}

	var formats []string
	doc.Find("img").Each(func(i int, s *goquery.Selection) {
		alt, exists := s.Attr("alt")
		if exists {
			alt = strings.TrimPrefix(alt, "《")
			alt = strings.TrimSuffix(alt, "》")
			formats = append(formats, alt)
		}
	})
	return formats
}

// parseSkillText converts skill HTML into readable text.
// Replaces <img> tags with their alt text and <br> with newlines.
func parseSkillText(html string) string {
	// Replace <br> and <br /> with newlines
	html = strings.ReplaceAll(html, "<br/>", "\n")
	html = strings.ReplaceAll(html, "<br />", "\n")
	html = strings.ReplaceAll(html, "<br>", "\n")

	reader := strings.NewReader(html)
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return stripHTML(html)
	}

	// Replace img elements with their alt text
	doc.Find("img").Each(func(i int, s *goquery.Selection) {
		alt, exists := s.Attr("alt")
		if exists {
			s.ReplaceWithHtml(alt)
		}
	})

	text := doc.Text()
	// Clean up multiple newlines
	lines := strings.Split(text, "\n")
	var cleaned []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			cleaned = append(cleaned, line)
		}
	}
	return strings.Join(cleaned, "\n")
}

// stripHTML removes all HTML tags from a string.
func stripHTML(s string) string {
	reader := strings.NewReader(s)
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return s
	}
	return doc.Text()
}

// normalizeText cleans up text by removing excess whitespace.
func normalizeText(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.TrimSpace(s)
	// Collapse multiple spaces
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	return s
}

// normalizeWhitespace collapses all whitespace sequences into single spaces.
func normalizeWhitespace(s string) string {
	fields := strings.Fields(s)
	return strings.Join(fields, " ")
}

// downloadImage downloads a single image to the image directory.
func (c *Crawler) downloadImage(ctx context.Context, imageURL, filename string) error {
	req, err := http.NewRequestWithContext(ctx, "GET", imageURL, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; WixossCrawler/1.0)")

	var resp *http.Response
	for attempt := 0; attempt < 3; attempt++ {
		resp, err = c.client.Do(req)
		if err == nil && resp.StatusCode == http.StatusOK {
			break
		}
		if resp != nil {
			resp.Body.Close()
		}
		if attempt < 2 {
			backoff := time.Duration(1<<uint(attempt)) * time.Second
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
		}
	}
	if err != nil {
		return fmt.Errorf("download %s: %w", imageURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d for %s", resp.StatusCode, imageURL)
	}

	outPath := filepath.Join(c.imageDir, filename)

	// Ensure parent directory exists
	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create dir %s: %w", dir, err)
	}

	f, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("create file %s: %w", outPath, err)
	}
	defer f.Close()

	if _, err := io.Copy(f, resp.Body); err != nil {
		return fmt.Errorf("write file %s: %w", outPath, err)
	}

	return nil
}

// imageFilename generates a filename from the image URL.
// e.g., https://...img/card/WX01/WX01-002.jpg -> WX01/WX01-002.jpg
func imageFilename(imageURL string) string {
	// Extract the path after /img/card/
	idx := strings.Index(imageURL, "/img/card/")
	if idx == -1 {
		// Fallback: use last two path segments
		parts := strings.Split(imageURL, "/")
		if len(parts) >= 2 {
			return filepath.Join(parts[len(parts)-2], parts[len(parts)-1])
		}
		return filepath.Base(imageURL)
	}
	return imageURL[idx+len("/img/card/"):]
}

// Run executes the crawl process.
func (c *Crawler) Run(ctx context.Context) error {
	// Create output directories
	if err := os.MkdirAll(c.outputDir, 0755); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}
	if !c.noImages {
		if err := os.MkdirAll(c.imageDir, 0755); err != nil {
			return fmt.Errorf("create image dir: %w", err)
		}
	}

	log.Printf("Starting crawl: card_id %d to %d (workers=%d, delay=%s)",
		c.startID, c.endID, c.workers, c.delay)

	// Channel for card IDs to crawl
	idChan := make(chan int, c.workers*2)

	// Channel for crawled cards
	cardChan := make(chan Card, c.workers*2)

	// Channel for images to download
	type imageJob struct {
		url      string
		filename string
	}
	imageChan := make(chan imageJob, c.imageWorkers*4)

	// Card collector goroutine
	var cards []Card
	var cardMu sync.Mutex
	cardDone := make(chan struct{})

	go func() {
		defer close(cardDone)
		for card := range cardChan {
			cardMu.Lock()
			cards = append(cards, card)
			cardMu.Unlock()
		}
	}()

	// Image download workers
	var imgWg sync.WaitGroup
	if !c.noImages {
		for i := 0; i < c.imageWorkers; i++ {
			imgWg.Add(1)
			go func() {
				defer imgWg.Done()
				for job := range imageChan {
					if err := c.downloadImage(ctx, job.url, job.filename); err != nil {
						if c.verbose {
							log.Printf("  [IMG ERR] %s: %v", job.filename, err)
						}
					}
					// Small delay between image downloads
					select {
					case <-ctx.Done():
						return
					case <-time.After(200 * time.Millisecond):
					}
				}
			}()
		}
	}

	// Page crawl workers
	var wg sync.WaitGroup
	for i := 0; i < c.workers; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for cardID := range idChan {
				select {
				case <-ctx.Done():
					return
				default:
				}

				doc, err := c.fetchPage(ctx, cardID)
				if err != nil {
					c.errors.Add(1)
					if c.verbose {
						log.Printf("  [ERR] card_id=%d: %v", cardID, err)
					}
					continue
				}

				card, ok := c.parseCard(doc, cardID)
				if !ok {
					c.notFound.Add(1)
					if c.verbose {
						log.Printf("  [SKIP] card_id=%d: not found", cardID)
					}
					continue
				}

				c.found.Add(1)

				// Queue image download
				if !c.noImages && card.ImageURL != "" {
					fname := imageFilename(card.ImageURL)
					card.ImageFile = fname
					imageChan <- imageJob{url: card.ImageURL, filename: fname}
				}

				cardChan <- *card

				if c.found.Load()%100 == 0 {
					log.Printf("  [PROGRESS] found=%d, not_found=%d, errors=%d (current card_id=%d)",
						c.found.Load(), c.notFound.Load(), c.errors.Load(), cardID)
				}

				// Rate limiting delay
				select {
				case <-ctx.Done():
					return
				case <-time.After(c.delay):
				}
			}
		}(i)
	}

	// Feed card IDs to workers
	// Use multiple goroutines feeding sequential ranges to each worker
	// to maintain approximate ordering while allowing parallelism
	go func() {
		defer close(idChan)
		for id := c.startID; id <= c.endID; id++ {
			select {
			case <-ctx.Done():
				return
			case idChan <- id:
			}
		}
	}()

	// Wait for all crawl workers to finish
	wg.Wait()

	// Close card channel and wait for collector
	close(cardChan)
	<-cardDone

	// Close image channel and wait for image workers
	close(imageChan)
	if !c.noImages {
		imgWg.Wait()
	}

	log.Printf("Crawl complete: found=%d, not_found=%d, errors=%d",
		c.found.Load(), c.notFound.Load(), c.errors.Load())

	// Sort cards by card_id
	sortCards(cards)

	// Save JSON
	result := CrawlResult{
		CrawledAt:  time.Now().UTC().Format(time.RFC3339),
		TotalCards: len(cards),
		Cards:      cards,
	}

	jsonPath := filepath.Join(c.outputDir, "cards.json")
	if err := saveJSON(result, jsonPath); err != nil {
		return fmt.Errorf("save JSON: %w", err)
	}

	log.Printf("Saved %d cards to %s", len(cards), jsonPath)
	return nil
}

// sortCards sorts cards by CardID in ascending order.
func sortCards(cards []Card) {
	for i := 1; i < len(cards); i++ {
		key := cards[i]
		j := i - 1
		for j >= 0 && cards[j].CardID > key.CardID {
			cards[j+1] = cards[j]
			j--
		}
		cards[j+1] = key
	}
}

// saveJSON writes the crawl result to a JSON file.
func saveJSON(result CrawlResult, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	encoder := json.NewEncoder(f)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	return encoder.Encode(result)
}

func main() {
	var opts CrawlerOpts

	flag.StringVar(&opts.OutputDir, "output", "output", "Output directory for JSON and images")
	flag.IntVar(&opts.StartID, "start", 1, "Starting card ID")
	flag.IntVar(&opts.EndID, "end", 10500, "Ending card ID (inclusive)")
	flag.IntVar(&opts.Workers, "workers", 5, "Number of concurrent page crawl workers")
	flag.IntVar(&opts.ImageWorkers, "image-workers", 3, "Number of concurrent image download workers")
	flag.DurationVar(&opts.Delay, "delay", 500*time.Millisecond, "Delay between requests per worker")
	flag.IntVar(&opts.MaxNotFound, "max-not-found", 200, "Stop after N consecutive not-found results")
	flag.BoolVar(&opts.NoImages, "no-images", false, "Skip image downloading")
	flag.BoolVar(&opts.Verbose, "verbose", false, "Verbose logging")
	flag.Parse()

	// Handle graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigChan
		log.Printf("Received signal %v, shutting down gracefully...", sig)
		cancel()
	}()

	crawler := NewCrawler(opts)
	if err := crawler.Run(ctx); err != nil {
		log.Fatalf("Crawl failed: %v", err)
	}
}
