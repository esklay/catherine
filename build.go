package main

import (
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed templates
var templatesFS embed.FS

//go:embed static
var staticFS embed.FS

type NavItem struct {
	Number string
	Label  string
	Href   string
	Slug   string
	Active bool
}

type LangLink struct {
	Code   string
	Label  string
	Name   string
	Href   string
	Active bool
}

type Site struct {
	Cfg      *Config
	Lang     Language
	Prefix   string
	Nav      []NavItem
	Ui       *UI
	Year     int
	Current  string
	Langs    []LangLink
	Styles   template.CSS
	Scripts  template.JS
	ArticleN int
}

// CardView связывает документ с сайтом для карточки статьи.
type CardView struct {
	Site *Site
	Doc  *Doc
}

func (s *Site) Card(d *Doc) CardView { return CardView{Site: s, Doc: d} }

// Href превращает путь внутри языка ("about.html", "library/x.html") в относительную
// ссылку с учётом языка и вложенности текущей страницы.
// Внешние ссылки, якоря и mailto/tel возвращаются как есть.
func (s *Site) Href(p string) string {
	if p == "" {
		return "#"
	}
	for _, ext := range []string{"http://", "https://", "mailto:", "tel:", "#", "//"} {
		if strings.HasPrefix(p, ext) {
			return p
		}
	}
	return s.Prefix + strings.TrimPrefix(s.Lang.Prefix, "/") + strings.TrimPrefix(p, "/")
}

// Author — имя автора: из ui.yaml (author_name), иначе из site.yaml.
func (s *Site) Author() string {
	if s.Ui != nil {
		if v, ok := s.Ui.Strings["author_name"]; ok && v != "" {
			return v
		}
	}
	return s.Cfg.Author
}

// Home возвращает ссылку на главную текущего языка.
func (s *Site) Home() string { return s.Href("index.html") }

type View struct {
	Site        *Site
	Page        *Doc
	Article     *Doc
	Articles    []*Doc
	Tags        []string
	Title       string
	Description string
	Canonical   string
	OGImage     string
	BodyClass   string
	Home        *Doc
	Alternates  []LangLink
}

type Builder struct {
	cfg        *Config
	contentDir string
	outDir     string
	langs      map[string]*LangContent
	styles     template.CSS
	scripts    template.JS
	tpls       map[string]*template.Template
	now        time.Time
}

func NewBuilder(cfg *Config, contentDir, outDir string) *Builder {
	b := &Builder{
		cfg:        cfg,
		contentDir: contentDir,
		outDir:     outDir,
		langs:      map[string]*LangContent{},
		tpls:       map[string]*template.Template{},
		now:        time.Now(),
	}
	if raw, err := templatesFS.ReadFile("templates/styles.css"); err == nil {
		b.styles = template.CSS(raw)
	}
	if raw, err := templatesFS.ReadFile("templates/app.js"); err == nil {
		b.scripts = template.JS(raw)
	}
	return b
}

// ---------- вспомогательное ----------

func depthPrefix(outPath string) string {
	depth := strings.Count(filepath.ToSlash(outPath), "/")
	return strings.Repeat("../", depth)
}

func (b *Builder) absURL(lang Language, urlPath string) string {
	base := strings.TrimRight(b.cfg.BaseURL, "/")
	p := strings.TrimPrefix(lang.Prefix, "/")
	return base + "/" + p + strings.TrimPrefix(urlPath, "/")
}

func (b *Builder) assetURL(rel string) string {
	base := strings.TrimRight(b.cfg.BaseURL, "/")
	return base + "/" + strings.TrimPrefix(rel, "/")
}

func (b *Builder) load() error {
	for _, lang := range b.cfg.Languages {
		lc, err := loadLang(b.cfg, lang, b.contentDir)
		if err != nil {
			return err
		}
		b.langs[lang.Code] = lc
	}
	// связываем переводы статей и страниц по имени файла
	for _, lang := range b.cfg.Languages {
		lc := b.langs[lang.Code]
		for _, other := range b.cfg.Languages {
			if other.Code == lang.Code {
				continue
			}
			ol := b.langs[other.Code]
			for base, doc := range lc.ByBase {
				if t, ok := ol.ByBase[base]; ok {
					doc.Translation = t
				}
			}
			for base, doc := range lc.BySlug {
				// index.html и library.html связываются по имени файла (ByBase),
				// в BySlug у них могут совпадать слаги с другими материалами
				if doc.URLPath == "library.html" || doc.URLPath == "index.html" {
					continue
				}
				if t, ok := ol.BySlug[base]; ok && doc.Translation == nil {
					doc.Translation = t
				}
			}
			if lc.Home != nil && ol.Home != nil {
				lc.Home.Translation = ol.Home
			}
		}
	}
	return nil
}

// ---------- шаблоны ----------

func (b *Builder) tmplFor(lang Language, kind string) (*template.Template, error) {
	key := lang.Code + "|" + kind
	if t, ok := b.tpls[key]; ok {
		return t, nil
	}
	lc := b.langs[lang.Code]
	ui := lc.UI

	funcs := template.FuncMap{
		"t": func(key string) string { return ui.Get(key) },
		// th — как t, но допускает инлайн-разметку (<em>) в заголовках
		"th": func(key string) template.HTML { return template.HTML(ui.Get(key)) },
		"rel": func(p string) string {
			if p == "" {
				return "#"
			}
			// внешние ссылки и якоря не трогаем
			if strings.HasPrefix(p, "http") || strings.HasPrefix(p, "mailto:") ||
				strings.HasPrefix(p, "tel:") || strings.HasPrefix(p, "#") {
				return p
			}
			return p
		},
		"num": func(i int) string { return fmt.Sprintf("%02d", i) },
		"dict": func(kv ...any) map[string]any {
			m := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				key, _ := kv[i].(string)
				m[key] = kv[i+1]
			}
			return m
		},
	}

	patterns := []string{"templates/layout.html.tmpl"}
	partials, _ := fs.Glob(templatesFS, "templates/partials/*.html.tmpl")
	patterns = append(patterns, partials...)

	kindFile := map[string]string{
		"home":     "templates/home.html.tmpl",
		"page":     "templates/page.html.tmpl",
		"library":  "templates/library.html.tmpl",
		"article":  "templates/article.html.tmpl",
		"contacts": "templates/contacts.html.tmpl",
	}[kind]
	if kindFile == "" {
		return nil, fmt.Errorf("неизвестный шаблон %q", kind)
	}
	patterns = append(patterns, kindFile)

	root, err := template.New("root").Funcs(funcs).ParseFS(templatesFS, patterns...)
	if err != nil {
		return nil, err
	}
	layout := root.Lookup("layout.html.tmpl")
	if layout == nil {
		return nil, fmt.Errorf("шаблон layout.html.tmpl не найден")
	}
	b.tpls[key] = layout
	return layout, nil
}

func (b *Builder) siteFor(lang Language, current string, prefix string) *Site {
	lc := b.langs[lang.Code]
	s := &Site{
		Cfg:      b.cfg,
		Lang:     lang,
		Prefix:   prefix,
		Ui:       lc.UI,
		Year:     b.now.Year(),
		Current:  current,
		Styles:   b.styles,
		Scripts:  b.scripts,
		ArticleN: len(lc.Articles),
	}
	for _, p := range lc.Pages {
		if p.FM.Menu == "" {
			continue
		}
		s.Nav = append(s.Nav, NavItem{
			Number: p.FM.Number,
			Label:  p.FM.Menu,
			Href:   p.URLPath,
			Slug:   p.FileBase,
			Active: p.FileBase == current,
		})
	}
	cur := b.currentDoc(lang.Code, current)
	for _, l := range b.cfg.Languages {
		lp := strings.TrimPrefix(l.Prefix, "/")
		var href string
		switch {
		case l.Code == lang.Code && cur != nil:
			href = prefix + lp + cur.URLPath
		case l.Code == lang.Code:
			href = prefix + lp + "index.html"
		case cur != nil && cur.Translation != nil:
			href = prefix + lp + cur.Translation.URLPath
		default:
			href = prefix + lp + "index.html"
		}
		s.Langs = append(s.Langs, LangLink{
			Code:   l.Code,
			Label:  l.Label,
			Name:   l.Name,
			Href:   href,
			Active: l.Code == lang.Code,
		})
	}
	return s
}

func (b *Builder) langHomeFor(code string) string {
	for _, l := range b.cfg.Languages {
		if l.Code == code {
			return strings.TrimPrefix(l.Prefix, "/")
		}
	}
	return ""
}

func (b *Builder) currentDoc(langCode, current string) *Doc {
	lc, ok := b.langs[langCode]
	if !ok {
		return nil
	}
	if current == "" {
		return lc.Home
	}
	if d, ok := lc.BySlug[current]; ok {
		return d
	}
	for _, a := range lc.Articles {
		if a.Slug == current {
			return a
		}
	}
	return nil
}

// ---------- запись ----------

func (b *Builder) fillAlternates(v *View, lang Language) {
	var cur *Doc
	if v.Article != nil {
		cur = v.Article
	} else {
		cur = v.Page
	}
	base := strings.TrimRight(b.cfg.BaseURL, "/")
	for _, l := range b.cfg.Languages {
		href := base + "/" + strings.TrimPrefix(l.Prefix, "/")
		if cur != nil {
			switch {
			case l.Code == lang.Code:
				href = b.absURL(lang, cur.URLPath)
			case cur.Translation != nil:
				href = b.absURL(l, cur.Translation.URLPath)
			}
		}
		v.Alternates = append(v.Alternates, LangLink{
			Code:   l.Code,
			Label:  l.Label,
			Name:   l.Name,
			Href:   href,
			Active: l.Code == lang.Code,
		})
	}
}

func (b *Builder) write(outPath string, v *View, kind string, lang Language) error {
	if v.Alternates == nil {
		b.fillAlternates(v, lang)
	}
	t, err := b.tmplFor(lang, kind)
	if err != nil {
		return err
	}
	full := filepath.Join(b.outDir, filepath.FromSlash(outPath))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	f, err := os.Create(full)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := t.Execute(f, v); err != nil {
		return fmt.Errorf("%s: %w", outPath, err)
	}
	return nil
}

func (b *Builder) Build() error {
	if err := b.load(); err != nil {
		return err
	}
	b.tpls = map[string]*template.Template{}
	if err := os.RemoveAll(b.outDir); err != nil {
		return err
	}
	if err := os.MkdirAll(b.outDir, 0o755); err != nil {
		return err
	}
	if err := copyStatic(staticFS, "static", b.outDir); err != nil {
		return err
	}
	// пользовательские медиа: content/media -> docs/media
	if err := copyDir(filepath.Join(b.contentDir, "media"), filepath.Join(b.outDir, "media")); err != nil {
		return err
	}
	for _, lang := range b.cfg.Languages {
		if err := b.buildLang(lang); err != nil {
			return err
		}
	}
	if err := b.writeSitemap(); err != nil {
		return err
	}
	if err := b.writeFeeds(); err != nil {
		return err
	}
	if err := b.writeExtras(); err != nil {
		return err
	}
	return nil
}

func (b *Builder) buildLang(lang Language) error {
	lc := b.langs[lang.Code]
	langRoot := strings.TrimPrefix(lang.Prefix, "/")

	// главная
	if lc.Home != nil {
		out := langRoot + "index.html"
		prefix := depthPrefix(out)
		s := b.siteFor(lang, "", prefix)
		latest := lc.Articles
		if len(latest) > 3 {
			latest = latest[:3]
		}
		v := &View{
			Site:        s,
			Page:        lc.Home,
			Home:        lc.Home,
			Articles:    latest,
			Title:       lc.Home.FM.Title + " — " + uiString(lc, "site_subtitle", b.cfg.Subtitle),
			Description: first(b.cfg.Description, lc.Home.FM.Lead),
			Canonical:   b.absURL(lang, "index.html"),
			OGImage:     b.ogImage(lang, lc.Home),
			BodyClass:   "is-home",
		}
		if err := b.write(out, v, "home", lang); err != nil {
			return err
		}
	}

	// страницы
	for _, p := range lc.Pages {
		out := langRoot + p.URLPath
		prefix := depthPrefix(out)
		s := b.siteFor(lang, p.FileBase, prefix)
		kind := "page"
		if p.FM.Layout == "library" {
			kind = "library"
		}
		if p.FM.Layout == "contacts" {
			kind = "contacts"
		}
		v := &View{
			Site:        s,
			Page:        p,
			Articles:    lc.Articles,
			Tags:        collectTags(lc.Articles),
			Title:       pageTitle(p, b.cfg),
			Description: first(p.FM.Seo, p.FM.Lead, p.Plain),
			Canonical:   b.absURL(lang, p.URLPath),
			OGImage:     b.ogImage(lang, p),
			BodyClass:   "is-" + p.FileBase,
		}
		if err := b.write(out, v, kind, lang); err != nil {
			return err
		}
	}

	// статьи
	for _, a := range lc.Articles {
		out := langRoot + a.URLPath
		prefix := depthPrefix(out)
		s := b.siteFor(lang, a.Slug, prefix)
		v := &View{
			Site:        s,
			Article:     a,
			Page:        a,
			Title:       a.FM.Title + " — " + b.cfg.Title,
			Description: first(a.FM.Seo, a.FM.Lead, a.Plain),
			Canonical:   b.absURL(lang, a.URLPath),
			OGImage:     b.ogImage(lang, a),
			BodyClass:   "is-article",
		}
		if err := b.write(out, v, "article", lang); err != nil {
			return err
		}
	}
	return nil
}

// uiString берёт строку из ui.yaml языка, иначе — значение из конфига.
func uiString(lc *LangContent, key, fallback string) string {
	if v := lc.UI.Get(key); v != "" && v != key {
		return v
	}
	return fallback
}

func pageTitle(p *Doc, cfg *Config) string {
	t := p.FM.Title
	if p.FM.Subtitle != "" {
		t += " — " + p.FM.Subtitle
	}
	if p.FM.Title == "" {
		return cfg.Title
	}
	return t + " — " + cfg.Title
}

func (b *Builder) ogImage(lang Language, d *Doc) string {
	if d == nil {
		return b.assetURL("images/slide-1.jpg")
	}
	img := d.FM.Cover
	if img == "" {
		img = d.FM.Image
	}
	if img == "" && len(d.FM.Slides) > 0 {
		img = d.FM.Slides[0].Image
	}
	if img == "" {
		return b.assetURL("images/slide-1.jpg")
	}
	if strings.HasPrefix(img, "http") {
		return img
	}
	return b.assetURL(img)
}

func collectTags(articles []*Doc) []string {
	seen := map[string]bool{}
	var tags []string
	for _, a := range articles {
		if a.FM.Tag != "" && !seen[a.FM.Tag] {
			seen[a.FM.Tag] = true
			tags = append(tags, a.FM.Tag)
		}
	}
	return tags
}

func first(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return truncate(strings.TrimSpace(v), 300)
		}
	}
	return ""
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	cut := string(r[:n])
	if i := strings.LastIndex(cut, " "); i > n/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,.;:—-") + "…"
}

func copyStatic(src embed.FS, root, dst string) error {
	return fs.WalkDir(src, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel := strings.TrimPrefix(p, root)
		target := filepath.Join(dst, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		data, err := src.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

// copyDir копирует каталог, если он существует.
func copyDir(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil || !info.IsDir() {
		return nil
	}
	return filepath.Walk(src, func(p string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

// ---------- sitemap, feed, служебные файлы ----------

func (b *Builder) writeSitemap() error {
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	sb.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">` + "\n")
	write := func(lang Language, p string, lastmod string) {
		sb.WriteString("  <url>\n")
		sb.WriteString("    <loc>" + xmlEscape(b.absURL(lang, p)) + "</loc>\n")
		if lastmod != "" {
			sb.WriteString("    <lastmod>" + lastmod + "</lastmod>\n")
		}
		sb.WriteString("  </url>\n")
	}
	for _, lang := range b.cfg.Languages {
		lc := b.langs[lang.Code]
		if lc.Home != nil {
			write(lang, "index.html", "")
		}
		for _, p := range lc.Pages {
			write(lang, p.URLPath, "")
		}
		for _, a := range lc.Articles {
			write(lang, a.URLPath, a.DateISO)
		}
	}
	sb.WriteString("</urlset>\n")
	return os.WriteFile(filepath.Join(b.outDir, "sitemap.xml"), []byte(sb.String()), 0o644)
}

func (b *Builder) writeFeeds() error {
	for _, lang := range b.cfg.Languages {
		lc := b.langs[lang.Code]
		var sb strings.Builder
		title := b.cfg.Title
		desc := b.cfg.Description
		if lang.Code != b.cfg.DefaultLang {
			title += " — " + lang.Name
		}
		sb.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
		sb.WriteString(`<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom">` + "\n<channel>\n")
		sb.WriteString("  <title>" + xmlEscape(title) + "</title>\n")
		sb.WriteString("  <link>" + xmlEscape(b.absURL(lang, "library.html")) + "</link>\n")
		sb.WriteString("  <description>" + xmlEscape(desc) + "</description>\n")
		sb.WriteString("  <language>" + lang.Code + "</language>\n")
		sb.WriteString(fmt.Sprintf("  <lastBuildDate>%s</lastBuildDate>\n", b.now.Format(time.RFC1123Z)))
		sb.WriteString("  <atom:link href=\"" + xmlEscape(b.absURL(lang, "feed.xml")) + "\" rel=\"self\" type=\"application/rss+xml\"/>\n")
		for _, a := range lc.Articles {
			if len(sb.String()) > 400000 {
				break
			}
			sb.WriteString("  <item>\n")
			sb.WriteString("    <title>" + xmlEscape(a.FM.Title) + "</title>\n")
			sb.WriteString("    <link>" + xmlEscape(b.absURL(lang, a.URLPath)) + "</link>\n")
			sb.WriteString("    <guid>" + xmlEscape(b.absURL(lang, a.URLPath)) + "</guid>\n")
			if !a.Date.IsZero() {
				sb.WriteString("    <pubDate>" + a.Date.Format(time.RFC1123Z) + "</pubDate>\n")
			}
			sb.WriteString("    <description>" + xmlEscape(first(a.FM.Lead, a.Plain)) + "</description>\n")
			sb.WriteString("  </item>\n")
		}
		sb.WriteString("</channel>\n</rss>\n")
		name := "feed.xml"
		if lang.Prefix != "" {
			name = strings.TrimPrefix(lang.Prefix, "/") + "feed.xml"
		}
		full := filepath.Join(b.outDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, []byte(sb.String()), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (b *Builder) writeExtras() error {
	// CNAME для GitHub Pages (свой домен).
	// Если domain не задан — удаляем прежний CNAME: пока файл лежит в папке сайта,
	// GitHub Pages перенаправляет адрес *.github.io на этот домен.
	if b.cfg.Domain == "" {
		if err := os.Remove(filepath.Join(b.outDir, "CNAME")); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if b.cfg.Domain != "" {
		if err := os.WriteFile(filepath.Join(b.outDir, "CNAME"), []byte(b.cfg.Domain+"\n"), 0o644); err != nil {
			return err
		}
	}
	// отключаем обработку Jekyll
	if err := os.WriteFile(filepath.Join(b.outDir, ".nojekyll"), []byte(""), 0o644); err != nil {
		return err
	}
	robots := "User-agent: *\nAllow: /\n"
	if b.cfg.BaseURL != "" {
		robots += "Sitemap: " + strings.TrimRight(b.cfg.BaseURL, "/") + "/sitemap.xml\n"
	}
	if err := os.WriteFile(filepath.Join(b.outDir, "robots.txt"), []byte(robots), 0o644); err != nil {
		return err
	}
	// 404
	lang := b.cfg.DefaultLanguage()
	lc := b.langs[lang.Code]
	ui := lc.UI
	s := b.siteFor(lang, "404", "")
	nf := &Doc{
		Lang:    lang.Code,
		Slug:    "404",
		URLPath: "404.html",
		FM: FrontMatter{
			Layout: "page",
			Title:  "404",
			Kicker: ui.Get("not_found_kicker"),
			Lead:   ui.Get("not_found_lead"),
			Menu:   "",
		},
		Body: template.HTML("<p>" + ui.Get("not_found_text") + "</p>"),
	}
	v := &View{
		Site:        s,
		Home:        lc.Home,
		Page:        nf,
		Title:       "404 — " + b.cfg.Title,
		Description: b.cfg.Description,
		Canonical:   b.absURL(lang, "404.html"),
		OGImage:     b.assetURL("images/slide-1.jpg"),
		BodyClass:   "is-404",
	}
	return b.write("404.html", v, "page", lang)
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")
	return r.Replace(s)
}
