package main

import (
	"fmt"

	yandexdisk "github.com/tigusigalpa/yandex-disk-go"
)

func main() {
	clientID := "9631cb48f7ee417c94926af324145138"
	authURL := yandexdisk.GetAuthorizationURL(clientID)

	fmt.Println("Перейдите по ссылке для авторизации:")
	fmt.Println(authURL)
	// Вывод: https://oauth.yandex.ru/authorize?response_type=token&client_id=<ClientID>
}
