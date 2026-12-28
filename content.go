package main

import (
	"bytes"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
	"gopkg.in/yaml.v3"
)

// ---------- front matter ----------

type Fact struct {
	Value string `yaml:"value"`
	Label string `yaml:"label"`
}

type Card struct {
	Number string `yaml:"number"`
	Title  string `yaml:"title"`
	Text   string `yaml:"text"`
	URL    string `yaml:"url"` // относительный путь внутри языка или slug страницы
	Meta   string `yaml:"meta"`
	Image  string `yaml:"image"`
}

type Event struct {
	Dates  string `yaml:"dates"`
	Title  string `yaml:"title"`
	Place  string `yaml:"place"`
	Format string `yaml:"format"`
	Price  string `yaml:"price"`
	URL    string `yaml:"url"`
	Status string `yaml:"status"`
}

type Principle struct {
	Title string `yaml:"title"`
	Text  string `yaml:"text"`
}

type QA struct {
	Q string `yaml:"q"`
	A string `yaml:"a"`
}

type Slide struct {
	Image  string `yaml:"image"`
	Kicker string `yaml:"kicker"`
	Title  string `yaml:"title"`
	Text   string `yaml:"text"`
	CTA    string `yaml:"cta"`
	URL    string `yaml:"url"`
}

type FrontMatter struct {
	Layout      string      `yaml:"layout"` // home | page | library | article | contacts
	Hero        string      `yaml:"hero"`   // "portrait" — шапка страницы с портретом справа
	Title       string      `yaml:"title"`
	Subtitle    string      `yaml:"subtitle"` // расшифровка раздела под заголовком
	Menu        string      `yaml:"menu"`     // короткая подпись в меню
	Number      string      `yaml:"number"`   // "03"
	Order       int         `yaml:"order"`
	Lead        string      `yaml:"lead"`
	Kicker      string      `yaml:"kicker"`
	Image       string      `yaml:"image"`
	ImageAlt    string      `yaml:"image_alt"`
	Cover       string      `yaml:"cover"`
	Tag         string      `yaml:"tag"`
	Date        string      `yaml:"date"`
	Slug        string      `yaml:"slug"`
	Seo         string      `yaml:"seo"`
	AuthorText  string      `yaml:"author_text"`
	Quote       string      `yaml:"quote"`
	QuoteAuthor string      `yaml:"quote_author"`
	QuoteRole   string      `yaml:"quote_role"`
	Draft       bool        `yaml:"draft"`
	Featured    bool        `yaml:"featured"`
	Facts       []Fact      `yaml:"facts"`
	Cards       []Card      `yaml:"cards"`
	Events      []Event     `yaml:"events"`
	FAQ         []QA        `yaml:"faq"`
	Slides      []Slide     `yaml:"slides"`
	Principles  []Principle `yaml:"principles"`
	Privacy     []Principle `yaml:"privacy"`
	Tags        []string    `yaml:"tags"`
}

// ---------- документ ----------

type Doc struct {
	Slug        string // идентификатор: имя файла без .md (для статей — перевод)
	Lang        string
	FileBase    string // имя файла без расширения
	FM          FrontMatter
	Body        template.HTML
	Plain       string
	Words       int
	Minutes     int
	Date        time.Time
	DateISO     string
	DateHuman   string
	URLPath     string // путь внутри языка: "about.html", "library/foo.html"
	OutPath     string // путь относительно каталога сборки
	Prev        *Doc
	Next        *Doc
	Translation *Doc
}

// Home — главная страница языка, Articles — статьи (по убыванию даты), Pages — остальные страницы.
type LangContent struct {
	Home     *Doc
	Pages    []*Doc
	Articles []*Doc
	BySlug   map[string]*Doc
	ByBase   map[string]*Doc
	UI       *UI
}

type UI struct {
	Months  []string          `yaml:"months"`
	Marquee []string          `yaml:"marquee"`
	Strings map[string]string `yaml:",inline"`
}

func (u *UI) Get(key string) string {
	if u == nil {
		return key
	}
	if v, ok := u.Strings[key]; ok {
		return v
	}
	return key
}

// ---------- загрузка ----------

var md = goldmark.New(
	goldmark.WithExtensions(extension.GFM, extension.Footnote, extension.DefinitionList, extension.Linkify),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	goldmark.WithRendererOptions(html.WithUnsafe()),
)

func splitFrontMatter(src []byte) ([]byte, []byte, error) {
	s := strings.ReplaceAll(string(src), "\r\n", "\n")
	if !strings.HasPrefix(s, "---") {
		return nil, src, nil
	}
	rest := strings.TrimPrefix(s, "---")
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return nil, nil, fmt.Errorf("не закрыт front matter")
	}
	fm := rest[:idx]
	body := rest[idx+4:]
	return []byte(fm), []byte(strings.TrimLeft(body, "\n")), nil
}

func plainText(h template.HTML) string {
	reTag := regexp.MustCompile(`<[^>]+>`)
	s := reTag.ReplaceAllString(string(h), " ")
	s = strings.ReplaceAll(s, "&nbsp;", " ")
	s = strings.ReplaceAll(s, "&amp;", "&")
	s = strings.ReplaceAll(s, "&laquo;", "«")
	s = strings.ReplaceAll(s, "&raquo;", "»")
	s = strings.ReplaceAll(s, "&mdash;", "—")
	s = strings.ReplaceAll(s, "&#39;", "'")
	s = strings.Join(strings.Fields(s), " ")
	return s
}

func countWords(s string) int {
	n := 0
	in := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if !in {
				n++
				in = true
			}
		} else {
			in = false
		}
	}
	return n
}

func parseDate(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02", "02.01.2006", "2006-01", "02/01/2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

func humanDate(t time.Time, ui *UI) string {
	if t.IsZero() {
		return ""
	}
	if ui != nil && len(ui.Months) >= 12 {
		return fmt.Sprintf("%d %s %d", t.Day(), ui.Months[int(t.Month())-1], t.Year())
	}
	return t.Format("2 January 2006")
}

func loadDoc(path, lang string, ui *UI) (*Doc, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	fmRaw, bodyRaw, err := splitFrontMatter(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	d := &Doc{Lang: lang}
	if fmRaw != nil {
		if err := yaml.Unmarshal(fmRaw, &d.FM); err != nil {
			return nil, fmt.Errorf("%s: разбор front matter: %w", path, err)
		}
	}
	var buf bytes.Buffer
	if err := md.Convert(bodyRaw, &buf); err != nil {
		return nil, fmt.Errorf("%s: разбор markdown: %w", path, err)
	}
	d.Body = template.HTML(buf.String())
	d.Plain = plainText(d.Body)
	d.Words = countWords(d.Plain)
	d.Minutes = d.Words / 180
	if d.Minutes < 1 {
		d.Minutes = 1
	}
	d.FileBase = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	d.Slug = d.FileBase
	if d.FM.Slug != "" {
		d.Slug = d.FM.Slug
	}
	d.Date = parseDate(d.FM.Date)
	if !d.Date.IsZero() {
		d.DateISO = d.Date.Format("2006-01-02")
	}
	d.DateHuman = humanDate(d.Date, ui)
	return d, nil
}

func loadLang(cfg *Config, lang Language, contentDir string) (*LangContent, error) {
	lc := &LangContent{
		BySlug: map[string]*Doc{},
		ByBase: map[string]*Doc{},
	}
	ui := &UI{}
	uiPath := filepath.Join(contentDir, lang.Code, "ui.yaml")
	if raw, err := os.ReadFile(uiPath); err == nil {
		if err := yaml.Unmarshal(raw, ui); err != nil {
			return nil, fmt.Errorf("%s: %w", uiPath, err)
		}
	}
	if ui.Strings == nil {
		ui.Strings = map[string]string{}
	}
	lc.UI = ui

	dir := filepath.Join(contentDir, lang.Code)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("нет каталога контента %s: %w", dir, err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".md") || strings.HasPrefix(name, "_") {
			continue
		}
		path := filepath.Join(dir, name)
		doc, err := loadDoc(path, lang.Code, ui)
		if err != nil {
			return nil, err
		}
		if doc.FM.Draft {
			continue
		}
		base := doc.FileBase
		switch {
		case base == "home":
			doc.URLPath = "index.html"
			lc.Home = doc
			lc.BySlug[base] = doc
			lc.ByBase[base] = doc
		case doc.FM.Layout == "library":
			doc.URLPath = "library.html"
			lc.Pages = append(lc.Pages, doc)
			lc.BySlug[base] = doc
			lc.ByBase[base] = doc
		default:
			doc.URLPath = base + ".html"
			lc.Pages = append(lc.Pages, doc)
			lc.BySlug[base] = doc
			lc.ByBase[base] = doc
			if doc.FM.Slug != "" {
				lc.BySlug[doc.FM.Slug] = doc
			}
		}
	}

	// статьи
	artDir := filepath.Join(dir, "articles")
	if ents, err := os.ReadDir(artDir); err == nil {
		for _, e := range ents {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || strings.HasPrefix(e.Name(), "_") {
				continue
			}
			path := filepath.Join(artDir, e.Name())
			doc, err := loadDoc(path, lang.Code, ui)
			if err != nil {
				return nil, err
			}
			if doc.FM.Draft {
				continue
			}
			if doc.FM.Layout == "" {
				doc.FM.Layout = "article"
			}
			doc.URLPath = "library/" + doc.Slug + ".html"
			lc.Articles = append(lc.Articles, doc)
			lc.ByBase[doc.FileBase] = doc
		}
	}
	sort.Slice(lc.Articles, func(i, j int) bool {
		a, b := lc.Articles[i], lc.Articles[j]
		if a.Date.Equal(b.Date) {
			return a.FM.Title < b.FM.Title
		}
		return a.Date.After(b.Date)
	})
	for i, a := range lc.Articles {
		if i > 0 {
			a.Prev = lc.Articles[i-1] // более новая
		}
		if i+1 < len(lc.Articles) {
			a.Next = lc.Articles[i+1] // более старая
		}
	}

	sort.SliceStable(lc.Pages, func(i, j int) bool {
		a, b := lc.Pages[i].FM.Order, lc.Pages[j].FM.Order
		if a == b {
			return lc.Pages[i].FileBase < lc.Pages[j].FileBase
		}
		return a < b
	})
	return lc, nil
}
