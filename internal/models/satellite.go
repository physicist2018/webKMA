package models

import (
	"database/sql"
	"time"
)

type SatelliteImage struct {
	ID             int64          `json:"id"`
	ImageDate      time.Time      `json:"image_date"`
	ImageURL       string         `json:"image_url"`
	FileName       string         `json:"file_name"`
	FileSize       int64          `json:"file_size"`
	DownloadedAt   time.Time      `json:"downloaded_at"`
	YandexDiskPath string         `json:"yandex_disk_path"`
	Status         string         `json:"status"` // downloaded, failed, skipped
	ErrorMessage   sql.NullString `json:"error_message,omitempty"`
}

type ImageMetadata struct {
	ImageDate      time.Time
	ImageURL       string
	FileName       string
	FileSize       int64
	DownloadedAt   time.Time
	YandexDiskPath string
}
