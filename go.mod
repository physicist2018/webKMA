module github.com/physicist2018/webkma

go 1.25

require (
	github.com/joho/godotenv v1.5.1
	github.com/mattn/go-sqlite3 v1.14.34
	github.com/robfig/cron/v3 v3.0.1
	github.com/tigusigalpa/yandex-disk-go v1.0.0
)

require (
	github.com/go-chi/chi/v5 v5.2.5
	github.com/go-telegram-bot-api/telegram-bot-api/v5 v5.5.1
)

replace github.com/tigusigalpa/yandex-disk-go => ../yandex-disk-go
