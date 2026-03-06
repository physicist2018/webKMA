package downloader

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/physicist2018/webkma/internal/config"
	"github.com/physicist2018/webkma/internal/models"
	"github.com/physicist2018/webkma/internal/storage"
)

type Downloader struct {
	config *config.Config
	db     *storage.Database
	ydb    *storage.YDiskStorage
	client *http.Client
}

func NewDownloader(cfg *config.Config, db *storage.Database, ydb *storage.YDiskStorage) *Downloader {
	return &Downloader{
		config: cfg,
		db:     db,
		ydb:    ydb,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (d *Downloader) GenerateImageURL(timestamp time.Time) string {
	// Format: 202603040240 (YYYYMMDDHHMM)
	timeStr := timestamp.Format("200601021504")
	return d.config.BaseURL + fmt.Sprintf(d.config.ImagePathPattern, timeStr)
}

func (d *Downloader) GenerateFileName(timestamp time.Time) string {
	return fmt.Sprintf("gk2a_ea_%s.png", timestamp.Format("20060102_1504"))
}

func (d *Downloader) GenerateYandexDiskPath(timestamp time.Time) string {
	// year := timestamp.Format("2006")
	// month := timestamp.Format("01")
	// day := timestamp.Format("02")
	return filepath.Join(d.config.YandexDiskBasePath, d.GenerateFileName(timestamp))
}

// /
func (d *Downloader) DownloadImage(url string) ([]byte, int64, error) {
	resp, err := d.client.Get(url)
	if err != nil {
		return nil, 0, fmt.Errorf("error downloading image: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	// Проверка Content-Type
	contentType := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "image/png") {
		return nil, 0, fmt.Errorf("unexpected content type: %s, expected image/png", contentType)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, fmt.Errorf("error reading response body: %w", err)
	}

	// Дополнительная проверка сигнатуры PNG (первые 8 байт)
	if len(data) < 8 {
		return nil, 0, fmt.Errorf("response too short to be a valid PNG image")
	}

	// PNG сигнатура: 137 80 78 71 13 10 26 10
	pngSignature := []byte{137, 80, 78, 71, 13, 10, 26, 10}
	if !bytes.HasPrefix(data, pngSignature) {
		return nil, 0, fmt.Errorf("invalid PNG signature")
	}

	return data, int64(len(data)), nil
}

func (d *Downloader) SaveTempFile(data []byte, fileName string) (string, error) {
	tempDir := "./temp"
	if err := os.MkdirAll(tempDir, 0755); err != nil {
		return "", fmt.Errorf("error creating temp directory: %w", err)
	}

	tempPath := filepath.Join(tempDir, fileName)
	if err := os.WriteFile(tempPath, data, 0644); err != nil {
		return "", fmt.Errorf("error saving temp file: %w", err)
	}

	return tempPath, nil
}

func (d *Downloader) ProcessImage(timestamp time.Time) error {
	imageURL := d.GenerateImageURL(timestamp)
	fileName := d.GenerateFileName(timestamp)

	log.Printf("Processing image: %s", fileName)

	// Check if image already exists in database
	exists, err := d.db.ImageExists(imageURL)
	if err != nil {
		return fmt.Errorf("error checking image existence: %w", err)
	}

	if exists {
		log.Printf("Image %s already downloaded, skipping", fileName)
		return nil
	}

	// Download image
	data, size, err := d.DownloadImage(imageURL)
	if err != nil {
		// Log failed attempt
		return fmt.Errorf("error downloading image %s: %w", fileName, err)
	}

	// Save to temp file (for demonstration - you'll replace with Yandex Disk upload)
	tempPath, err := d.SaveTempFile(data, fileName)
	if err != nil {
		return fmt.Errorf("error saving temp file: %w", err)
	}

	// Here you would upload to Yandex Disk
	// For now, we'll just log the path
	yandexPath := d.GenerateYandexDiskPath(timestamp)
	log.Printf("File would be uploaded to Yandex Disk: %s", yandexPath)
	log.Printf("Temp file saved at: %s", tempPath)
	d.ydb.SaveFile(imageURL, yandexPath)

	// Save metadata to database
	metadata := &models.ImageMetadata{
		ImageDate:      timestamp,
		ImageURL:       imageURL,
		FileName:       fileName,
		FileSize:       size,
		DownloadedAt:   time.Now(),
		YandexDiskPath: yandexPath,
	}

	if err := d.db.SaveImageMetadata(metadata); err != nil {
		return fmt.Errorf("error saving metadata: %w", err)
	}

	log.Printf("Successfully processed image: %s (%d bytes)", fileName, size)
	return nil
}
