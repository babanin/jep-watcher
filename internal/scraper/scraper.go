package scraper

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ivanfetch/jep-watcher/internal/storage"
)

type Scraper struct {
	baseURL    string
	httpClient *http.Client
}

func New(baseURL string) *Scraper {
	return &Scraper{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (s *Scraper) FetchIndex() ([]*storage.JEPEntry, error) {
	url := s.baseURL + "/0"
	resp, err := s.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("fetch index: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch index: status %d", resp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("parse index: %w", err)
	}

	var entries []*storage.JEPEntry
	now := time.Now()

	doc.Find("table.jeps tr").Each(func(i int, row *goquery.Selection) {
		entry := s.parseJEPRow(row, now)
		if entry != nil {
			entries = append(entries, entry)
		}
	})

	return entries, nil
}

func (s *Scraper) parseJEPRow(row *goquery.Selection, now time.Time) *storage.JEPEntry {
	cells := row.Find("td")
	if cells.Length() < 2 {
		return nil
	}

	var entry storage.JEPEntry
	entry.LastCheck = now

	link := row.Find("a[href^='/jeps/']")
	if link.Length() == 0 {
		return nil
	}

	href, exists := link.Attr("href")
	if !exists {
		return nil
	}

	numStr := strings.TrimPrefix(href, "/jeps/")
	num, err := strconv.Atoi(numStr)
	if err != nil || num == 0 {
		return nil
	}

	entry.Number = num
	entry.Title = strings.TrimSpace(link.Text())
	entry.URL = s.baseURL + "/" + numStr

	cells.Each(func(i int, cell *goquery.Selection) {
		text := strings.TrimSpace(cell.Text())
		class, _ := cell.Attr("class")

		switch {
		case strings.Contains(class, "jep"):
			// Skip the type indicator column
		case strings.Contains(class, "cl"):
			entry.Status = s.expandStatus(text)
		case strings.Contains(class, "cm"):
			entry.Component = text
		case strings.Contains(class, "cr"):
			if entry.Component != "" && text != "" {
				entry.Component += " / " + text
			} else if text != "" {
				entry.Component = text
			}
		}
	})

	typeCell := cells.First()
	typeText := strings.TrimSpace(typeCell.Text())
	entry.Type = s.expandType(typeText)

	return &entry
}

func (s *Scraper) expandStatus(abbrev string) string {
	statusMap := map[string]string{
		"Act": "Active",
		"Can": "Candidate",
		"Com": "Completed",
		"Sub": "Submitted",
		"Dra": "Draft",
		"Clo": "Closed",
		"Tar": "Targeted",
		"Int": "Integrated",
		"Pro": "Proposed to Target",
		"Wit": "Withdrawn",
	}
	if expanded, ok := statusMap[abbrev]; ok {
		return expanded
	}
	return abbrev
}

func (s *Scraper) expandType(abbrev string) string {
	typeMap := map[string]string{
		"F": "Feature",
		"S": "Service",
		"I": "Informational",
		"P": "Process",
	}
	if expanded, ok := typeMap[abbrev]; ok {
		return expanded
	}
	return abbrev
}

func (s *Scraper) FetchJEP(number int) (*storage.JEPContent, error) {
	url := fmt.Sprintf("%s/%d", s.baseURL, number)
	resp, err := s.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("fetch jep %d: %w", number, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch jep %d: status %d", number, resp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("parse jep %d: %w", number, err)
	}

	jep := &storage.JEPContent{
		Number:    number,
		Metadata:  make(map[string]string),
		FetchedAt: time.Now(),
	}

	title := doc.Find("h1").First().Text()
	jep.Title = strings.TrimSpace(title)

	doc.Find("table.head tr").Each(func(i int, row *goquery.Selection) {
		key := strings.TrimSpace(row.Find("td").First().Text())
		key = strings.TrimSuffix(key, ":")
		value := strings.TrimSpace(row.Find("td").Last().Text())
		if key != "" && value != "" {
			jep.Metadata[key] = value
		}
	})

	if created, ok := jep.Metadata["Created"]; ok {
		if t, err := time.Parse("2006/01/02", created); err == nil {
			jep.Created = t
		}
	}

	if updated, ok := jep.Metadata["Updated"]; ok {
		if t, err := time.Parse("2006/01/02", updated); err == nil {
			jep.Updated = t
		}
	}

	var contentBuilder strings.Builder

	doc.Find("div.markdown, #main, .content").Each(func(i int, sel *goquery.Selection) {
		contentBuilder.WriteString(s.extractText(sel))
	})

	if contentBuilder.Len() == 0 {
		doc.Find("body").Each(func(i int, sel *goquery.Selection) {
			sel.Find("h2, h3, h4, p, li, pre").Each(func(j int, elem *goquery.Selection) {
				text := strings.TrimSpace(elem.Text())
				if text != "" {
					contentBuilder.WriteString(text)
					contentBuilder.WriteString("\n\n")
				}
			})
		})
	}

	jep.Content = contentBuilder.String()

	hash := sha256.Sum256([]byte(jep.Content))
	jep.ContentHash = hex.EncodeToString(hash[:])

	return jep, nil
}

func (s *Scraper) extractText(sel *goquery.Selection) string {
	var builder strings.Builder

	sel.Find("h1, h2, h3, h4, h5, h6").Each(func(i int, elem *goquery.Selection) {
		text := strings.TrimSpace(elem.Text())
		if text != "" {
			builder.WriteString("## ")
			builder.WriteString(text)
			builder.WriteString("\n\n")
		}
	})

	sel.Find("p").Each(func(i int, elem *goquery.Selection) {
		text := strings.TrimSpace(elem.Text())
		if text != "" {
			builder.WriteString(text)
			builder.WriteString("\n\n")
		}
	})

	sel.Find("li").Each(func(i int, elem *goquery.Selection) {
		text := strings.TrimSpace(elem.Text())
		if text != "" {
			builder.WriteString("- ")
			builder.WriteString(text)
			builder.WriteString("\n")
		}
	})

	sel.Find("pre, code").Each(func(i int, elem *goquery.Selection) {
		text := strings.TrimSpace(elem.Text())
		if text != "" {
			builder.WriteString("```\n")
			builder.WriteString(text)
			builder.WriteString("\n```\n\n")
		}
	})

	return builder.String()
}

var jepNumberRegex = regexp.MustCompile(`JEP\s+(\d+)`)

func ExtractJEPNumber(text string) int {
	matches := jepNumberRegex.FindStringSubmatch(text)
	if len(matches) > 1 {
		num, _ := strconv.Atoi(matches[1])
		return num
	}
	return 0
}
