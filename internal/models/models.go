package models

import "time"

// StatsResponse DTO для ответа статистики
type StatsResponse struct {
	TotalImages int          `json:"total_images"`
	Downloaded  int          `json:"downloaded"`
	Failed      int          `json:"failed"`
	LatestImage *LatestImage `json:"latest_image,omitempty"`
}

// LatestImage DTO для информации о последнем изображении
type LatestImage struct {
	ImageDate    time.Time `json:"image_date"`
	ImageURL     string    `json:"image_url"`
	FileName     string    `json:"file_name"`
	DownloadedAt time.Time `json:"downloaded_at"`
}

// ImageResponse DTO для ответа с информацией об изображении
type ImageResponse struct {
	ID             int64     `json:"id"`
	ImageDate      time.Time `json:"image_date"`
	ImageURL       string    `json:"image_url"`
	FileName       string    `json:"file_name"`
	FileSize       int64     `json:"file_size"`
	DownloadedAt   time.Time `json:"downloaded_at"`
	YandexDiskPath string    `json:"yandex_disk_path"`
	Status         string    `json:"status"`
	ErrorMessage   string    `json:"error_message,omitempty"`
	DownloadURL    string    `json:"download_url,omitempty"`
}

// ImagesListResponse DTO для ответа со списком изображений
type ImagesListResponse struct {
	Images []ImageResponse `json:"images"`
}

// PaginatedResponse DTO для пагинированного ответа
type PaginatedResponse struct {
	Total       int             `json:"total"`
	Page        int             `json:"page"`
	Limit       int             `json:"limit"`
	TotalPages  int             `json:"total_pages"`
	HasNext     bool            `json:"has_next"`
	HasPrevious bool            `json:"has_previous"`
	Images      []ImageResponse `json:"images"`
}

// ConvertSatelliteImageToResponse конвертирует SatelliteImage в ImageResponse
func ConvertSatelliteImageToResponse(img SatelliteImage) ImageResponse {
	return ImageResponse{
		ID:             img.ID,
		ImageDate:      img.ImageDate,
		ImageURL:       img.ImageURL,
		FileName:       img.FileName,
		FileSize:       img.FileSize,
		DownloadedAt:   img.DownloadedAt,
		YandexDiskPath: img.YandexDiskPath,
		Status:         img.Status,
		ErrorMessage:   img.ErrorMessage.String,
	}
}

// ConvertSatelliteImagesToResponse конвертирует список SatelliteImage в список ImageResponse
func ConvertSatelliteImagesToResponse(images []SatelliteImage) []ImageResponse {
	result := make([]ImageResponse, len(images))
	for i, img := range images {
		result[i] = ConvertSatelliteImageToResponse(img)
	}
	return result
}
