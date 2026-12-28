.PHONY: build serve dev clean

# сборка сайта в ./docs
build:
	go run .

# сборка + локальный сервер на http://localhost:8080
serve:
	go run . -serve :8080

# сервер с пересборкой на каждый запрос (удобно при правке текстов и стилей)
dev:
	go run . -serve :8080 -dev

clean:
	rm -rf docs
