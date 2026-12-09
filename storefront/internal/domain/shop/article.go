package shop

import (
	"net/url"
	"regexp"
	"strings"
	"time"
)

type ArticleSection struct {
	Heading    string   `json:"heading"`
	Paragraphs []string `json:"paragraphs"`
}
type Article struct {
	ID          string           `json:"id"`
	Slug        string           `json:"slug"`
	Title       string           `json:"title"`
	Excerpt     string           `json:"excerpt"`
	Image       string           `json:"image,omitempty"`
	Author      string           `json:"author"`
	Published   bool             `json:"published"`
	PublishedAt time.Time        `json:"publishedAt"`
	ModifiedAt  time.Time        `json:"modifiedAt"`
	Sections    []ArticleSection `json:"sections,omitempty"`
	Links       []ContentLink    `json:"links,omitempty"`
}

func (a Article) Validate() error {
	if a.ID == "" || !regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,99}$`).MatchString(a.Slug) || strings.TrimSpace(a.Title) == "" || len(a.Title) > 400 || len(a.Excerpt) > 2000 || len(a.Author) > 200 || a.PublishedAt.IsZero() || a.ModifiedAt.Before(a.PublishedAt) || len(a.Sections) == 0 || len(a.Sections) > 30 || a.Image != "" && !LocalImage(a.Image) {
		return ErrInvalid
	}
	for _, s := range a.Sections {
		if len(s.Heading) > 400 || len(s.Paragraphs) == 0 || len(s.Paragraphs) > 20 {
			return ErrInvalid
		}
		for _, p := range s.Paragraphs {
			if len(p) > 16000 {
				return ErrInvalid
			}
		}
	}
	for _, link := range a.Links {
		u, e := url.Parse(link.URL)
		if e != nil || u.IsAbs() || !strings.HasPrefix(link.URL, "/") || strings.HasPrefix(link.URL, "//") || strings.ContainsAny(link.URL, "\r\n\\") || len(link.Label) > 300 {
			return ErrInvalid
		}
	}
	return nil
}

type SEOCounts struct{ Products, Articles int }
type SEOItem struct {
	Slug, Image string
	ModifiedAt  time.Time
}

type ReturnPolicy struct {
	Mode   string `json:"mode,omitempty"`
	Notice string `json:"notice,omitempty"`
}
