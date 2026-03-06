package main

import (
	"fmt"
	"log"
	"os"

	"github.com/joho/godotenv"
	yandexdisk "github.com/tigusigalpa/yandex-disk-go"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file")
	}

	accessToken := os.Getenv("YANDEX_DISK_TOKEN")
	if accessToken == "" {
		log.Fatal("YANDEX_DISK_TOKEN environment variable is not set")
	}

	client := yandexdisk.NewClient(accessToken)

	_, err = client.GetMeta("/disk/kma/gk2a_ami_le2_adps_ea020lc_202603040240.png", nil)
	if err != nil {
		log.Println(err.Error())
		// Загрузка из интернета
		result, err := client.UploadFromURL("https://www.kma.go.kr/w/repositary/image/sat/gk2a/EA/gk2a_ami_le2_adps_ea020lc_202603040240.thn.png", "/disk/kma/gk2a_ami_le2_adps_ea020lc_202603040240.png", false)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(result)
	}

}
