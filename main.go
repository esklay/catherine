// Человековедение — генератор статического сайта.
//
//	go run .                      # собрать сайт в ./docs
//	go run . -serve :8080         # собрать и поднять локальный сервер
//	go run . -serve :8080 -dev    # сервер с пересборкой на каждый запрос
package main

import (
	"flag"
	"log"
	"net/http"
	"sync"
	"time"
)

func main() {
	configPath := flag.String("config", "site.yaml", "путь к файлу настроек сайта")
	contentDir := flag.String("content", "content", "каталог с контентом (markdown)")
	outDir := flag.String("out", "docs", "каталог сборки (его содержимое перезаписывается)")
	serveAddr := flag.String("serve", "", "адрес локального сервера, например :8080")
	dev := flag.Bool("dev", false, "пересобирать сайт перед каждым запросом (вместе с -serve)")
	flag.Parse()

	cfg, err := LoadConfig(*configPath)
	if err != nil {
		log.Fatal(err)
	}
	b := NewBuilder(cfg, *contentDir, *outDir)
	start := time.Now()
	if err := b.Build(); err != nil {
		log.Fatalf("сборка: %v", err)
	}
	log.Printf("сайт собран в %s за %s", *outDir, time.Since(start).Round(time.Millisecond))

	if *serveAddr == "" {
		return
	}

	var mu sync.Mutex
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if *dev {
			mu.Lock()
			if err := b.Build(); err != nil {
				mu.Unlock()
				http.Error(w, "ошибка сборки: "+err.Error(), http.StatusInternalServerError)
				return
			}
			mu.Unlock()
		}
		http.FileServer(http.Dir(*outDir)).ServeHTTP(w, r)
	})
	log.Printf("локальный сервер: http://localhost%s", *serveAddr)
	if err := http.ListenAndServe(*serveAddr, handler); err != nil {
		log.Fatal(err)
	}
}
