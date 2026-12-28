package main

import (
	"fmt"
	"html/template"
	"os"

	"gopkg.in/yaml.v3"
)

// Language описывает один язык сайта.
// Prefix — подкаталог сборки: "" для основного языка, "en/" для английского.
type Language struct {
	Code     string `yaml:"code"`      // ru
	Label    string `yaml:"label"`     // RU
	Name     string `yaml:"name"`      // Русский
	Prefix   string `yaml:"prefix"`    // ""
	HTMLName string `yaml:"html_name"` // ru
	Locale   string `yaml:"locale"`    // ru_RU
}

type Contacts struct {
	Email    string `yaml:"email"`
	Telegram string `yaml:"telegram"` // полная ссылка https://t.me/...
	WhatsApp string `yaml:"whatsapp"`
	Phone    string `yaml:"phone"`
	City     string `yaml:"city"`
	Note     string `yaml:"note"`
}

type Social struct {
	Label string `yaml:"label"`
	URL   string `yaml:"url"`
}

type Config struct {
	Title        string     `yaml:"title"`        // Человековедение
	Subtitle     string     `yaml:"subtitle"`     // Антропология внутренней жизни
	Author       string     `yaml:"author"`       // Имя Фамилия
	AuthorRole   string     `yaml:"author_role"`  // Автор и создатель проекта
	Description  string     `yaml:"description"`  // meta description по умолчанию
	BaseURL      string     `yaml:"base_url"`     // https://example.com
	Domain       string     `yaml:"domain"`       // example.com (для CNAME)
	DefaultLang  string     `yaml:"default_lang"` // ru
	FormEndpoint string     `yaml:"form_endpoint"`
	Contacts     Contacts   `yaml:"contacts"`
	Socials      []Social   `yaml:"socials"`
	Languages    []Language `yaml:"languages"`
	FooterNote   string     `yaml:"footer_note"`
	Analytics    string     `yaml:"analytics"` // вставляется как есть в <head> (напр. Plausible)
	Marquee      *bool      `yaml:"marquee"`   // бегущая строка на главной; не задано — включена
}

// ShowMarquee — показывать ли бегущую строку на главной.
// В site.yaml: marquee: false — блок не выводится, вёрстка как без полосы.
func (c Config) ShowMarquee() bool {
	if c.Marquee == nil {
		return true
	}
	return *c.Marquee
}

func LoadConfig(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("конфиг %s: %w", path, err)
	}
	var c Config
	if err := yaml.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("разбор %s: %w", path, err)
	}
	if len(c.Languages) == 0 {
		c.Languages = []Language{{Code: "ru", Label: "RU", Name: "Русский", HTMLName: "ru", Locale: "ru_RU"}}
	}
	if c.DefaultLang == "" {
		c.DefaultLang = c.Languages[0].Code
	}
	if c.BaseURL == "" {
		c.BaseURL = "https://example.com"
	}
	return &c, nil
}

// AnalyticsHTML возвращает код счётчика как есть (Plausible, GA и т.п.)
func (c *Config) AnalyticsHTML() template.HTML { return template.HTML(c.Analytics) }

func (c *Config) Lang(code string) (Language, bool) {
	for _, l := range c.Languages {
		if l.Code == code {
			return l, true
		}
	}
	return Language{}, false
}

func (c *Config) DefaultLanguage() Language {
	l, _ := c.Lang(c.DefaultLang)
	return l
}
