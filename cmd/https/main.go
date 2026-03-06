package main

import (
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
)

func main() {
	r := chi.NewRouter()

	// Добавляем маршруты
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("Hello, HTTPS!"))
	})

	r.Get("/api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status": "ok"}`))
	})

	// Запускаем сервер с SSL
	log.Println("Запуск HTTPS-сервера на :443...")
	err := http.ListenAndServeTLS(":443", "cert/cert.pem", "cert/key.pem", r)
	if err != nil {
		log.Fatal(err)
	}
}
