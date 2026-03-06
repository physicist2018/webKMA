package storage

import (
	"database/sql"
	"fmt"
	"log"
	"time"

	"github.com/physicist2018/webkma/internal/models"
	_ "modernc.org/sqlite"
)

type Database struct {
	db *sql.DB
}

func NewDatabase(dbPath string) (*Database, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("error opening database: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("error connecting to database: %w", err)
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(time.Hour)

	if err := createTable(db); err != nil {
		return nil, fmt.Errorf("error creating table: %w", err)
	}

	return &Database{db: db}, nil
}

func createTable(db *sql.DB) error {
	query := `
    CREATE TABLE IF NOT EXISTS satellite_images (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        image_date DATETIME NOT NULL,
        image_url TEXT NOT NULL,
        file_name TEXT NOT NULL,
        file_size INTEGER,
        downloaded_at DATETIME,
        yandex_disk_path TEXT,
        status TEXT NOT NULL,
        error_message TEXT,
        UNIQUE(image_url)
    );

    CREATE INDEX IF NOT EXISTS idx_image_date ON satellite_images(image_date);
    CREATE INDEX IF NOT EXISTS idx_status ON satellite_images(status);
    `

	_, err := db.Exec(query)
	return err
}

func (d *Database) Close() error {
	return d.db.Close()
}

func (d *Database) SaveImageMetadata(metadata *models.ImageMetadata) error {
	query := `
    INSERT OR REPLACE INTO satellite_images
    (image_date, image_url, file_name, file_size, downloaded_at, yandex_disk_path, status)
    VALUES (?, ?, ?, ?, ?, ?, ?)
    `

	result, err := d.db.Exec(query,
		metadata.ImageDate,
		metadata.ImageURL,
		metadata.FileName,
		metadata.FileSize,
		metadata.DownloadedAt,
		metadata.YandexDiskPath,
		"downloaded",
	)

	if err != nil {
		return fmt.Errorf("error saving metadata: %w", err)
	}

	id, _ := result.LastInsertId()
	log.Printf("Saved image metadata with ID: %d", id)

	return nil
}

func (d *Database) ImageExists(imageURL string) (bool, error) {
	var count int
	query := "SELECT COUNT(*) FROM satellite_images WHERE image_url = ?"

	err := d.db.QueryRow(query, imageURL).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("error checking image existence: %w", err)
	}

	return count > 0, nil
}

func (d *Database) GetImagesByDateRange(startDate, endDate time.Time) ([]models.SatelliteImage, error) {
	query := `
    SELECT id, image_date, image_url, file_name, file_size, downloaded_at,
           yandex_disk_path, status, error_message
    FROM satellite_images
    WHERE image_date BETWEEN ? AND ?
    ORDER BY image_date DESC
    `

	rows, err := d.db.Query(query, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("error querying images: %w", err)
	}
	defer rows.Close()

	var images []models.SatelliteImage
	for rows.Next() {
		var img models.SatelliteImage
		err := rows.Scan(
			&img.ID, &img.ImageDate, &img.ImageURL, &img.FileName,
			&img.FileSize, &img.DownloadedAt, &img.YandexDiskPath,
			&img.Status, &img.ErrorMessage,
		)
		if err != nil {
			return nil, fmt.Errorf("error scanning row: %w", err)
		}
		images = append(images, img)
	}

	return images, nil
}

func (d *Database) GetStats() (*models.StatsResponse, error) {
	stats := &models.StatsResponse{}

	// Total images
	err := d.db.QueryRow("SELECT COUNT(*) FROM satellite_images").Scan(&stats.TotalImages)
	if err != nil {
		return nil, err
	}

	// Images by status
	d.db.QueryRow("SELECT COUNT(*) FROM satellite_images WHERE status = 'downloaded'").Scan(&stats.Downloaded)
	d.db.QueryRow("SELECT COUNT(*) FROM satellite_images WHERE status = 'failed'").Scan(&stats.Failed)

	// Latest image
	var latest models.SatelliteImage
	err = d.db.QueryRow(`
        SELECT id, image_date, image_url, file_name, downloaded_at,
               file_size, yandex_disk_path, status, error_message
        FROM satellite_images
        WHERE status = 'downloaded'
        ORDER BY image_date DESC LIMIT 1
    `).Scan(
		&latest.ID,
		&latest.ImageDate,
		&latest.ImageURL,
		&latest.FileName,
		&latest.DownloadedAt,
		&latest.FileSize,
		&latest.YandexDiskPath,
		&latest.Status,
		&latest.ErrorMessage,
	)

	if err == nil {
		latestImage := &models.LatestImage{
			ImageDate:    latest.ImageDate,
			ImageURL:     latest.ImageURL,
			FileName:     latest.FileName,
			DownloadedAt: latest.DownloadedAt,
		}
		stats.LatestImage = latestImage
	} else if err != sql.ErrNoRows {
		// Если есть ошибка кроме "нет строк", возвращаем ее
		return nil, err
	}
	// Если нет строк (sql.ErrNoRows), просто оставляем LatestImage как nil

	return stats, nil
}

func (d *Database) GetImageByID(id int64) (*models.SatelliteImage, error) {
	query := `
    SELECT id, image_date, image_url, file_name, file_size, downloaded_at,
           yandex_disk_path, status, error_message
    FROM satellite_images
    WHERE id = ?
    `

	var img models.SatelliteImage
	err := d.db.QueryRow(query, id).Scan(
		&img.ID, &img.ImageDate, &img.ImageURL, &img.FileName,
		&img.FileSize, &img.DownloadedAt, &img.YandexDiskPath,
		&img.Status, &img.ErrorMessage,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("image with ID %d not found", id)
		}
		return nil, fmt.Errorf("error getting image by ID: %w", err)
	}

	return &img, nil
}

func (d *Database) GetAllImages(limit, offset int) ([]models.SatelliteImage, error) {
	query := `
	SELECT id, image_date, image_url, file_name, file_size, downloaded_at,
		   yandex_disk_path, status, error_message
	FROM satellite_images
	ORDER BY image_date DESC
	LIMIT ? OFFSET ?
	`

	rows, err := d.db.Query(query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("error querying all images: %w", err)
	}
	defer rows.Close()

	var images []models.SatelliteImage
	for rows.Next() {
		var img models.SatelliteImage
		err := rows.Scan(
			&img.ID, &img.ImageDate, &img.ImageURL, &img.FileName,
			&img.FileSize, &img.DownloadedAt, &img.YandexDiskPath,
			&img.Status, &img.ErrorMessage,
		)
		if err != nil {
			return nil, fmt.Errorf("error scanning row: %w", err)
		}
		images = append(images, img)
	}

	return images, nil
}

func (d *Database) GetTotalImagesCount() (int, error) {
	var count int
	query := "SELECT COUNT(*) FROM satellite_images"

	err := d.db.QueryRow(query).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("error getting total images count: %w", err)
	}

	return count, nil
}
