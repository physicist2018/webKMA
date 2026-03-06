package storage

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	yandexdisk "github.com/tigusigalpa/yandex-disk-go"
)

type YDiskStorage struct {
	client *yandexdisk.Client
}

func NewYDiskStorage() *YDiskStorage {

	accessToken := os.Getenv("YANDEX_DISK_TOKEN")
	if accessToken == "" {
		log.Fatal("YANDEX_DISK_TOKEN environment variable is not set")
	}

	client := yandexdisk.NewClient(accessToken)
	return &YDiskStorage{
		client: client,
	}
}

func (d *YDiskStorage) SaveFile(imageURL string, yandexPath string) error {
	_, err := d.client.UploadFromURL(imageURL, yandexPath, false)

	if err != nil {
		log.Println(err)
	}
	return err
}

func (d *YDiskStorage) DownloadFile(yandexPath string, localPath string) error {
	// Создаем директорию, если она не существует
	dir := filepath.Dir(localPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	// Скачиваем файл
	err := d.client.DownloadFile(yandexPath, localPath)
	if err != nil {
		return fmt.Errorf("failed to download file from Yandex Disk: %w", err)
	}

	log.Printf("File downloaded successfully: %s", localPath)
	return nil
}

func (d *YDiskStorage) GetFileInfo(yandexPath string) (*yandexdisk.Resource, error) {
	resource, err := d.client.GetMeta(yandexPath, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get file info from Yandex Disk: %w", err)
	}
	return resource, nil
}
