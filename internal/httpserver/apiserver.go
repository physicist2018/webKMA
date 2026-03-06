package httpserver

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/physicist2018/webkma/internal/models"
	"github.com/physicist2018/webkma/internal/storage"
)

// APIServer представляет HTTP сервер API
type APIServer struct {
	db  *storage.Database
	ydb *storage.YDiskStorage
}

// NewAPIServer создает новый экземпляр APIServer
func NewAPIServer(db *storage.Database, ydb *storage.YDiskStorage) *APIServer {
	return &APIServer{
		db:  db,
		ydb: ydb,
	}
}

// Start запускает HTTP сервер
func (s *APIServer) Start(addr string) error {
	r := chi.NewRouter()

	// Middleware
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.RealIP)

	// Setup routes
	s.setupRoutes(r)

	// Start server
	return http.ListenAndServe(addr, r)
	//return http.ListenAndServeTLS(addr, "cert/cert.pem", "cert/key.pem", r)
}

// setupRoutes настраивает все маршруты API
func (s *APIServer) setupRoutes(r chi.Router) {
	// API routes
	r.Route("/api", func(r chi.Router) {
		r.Get("/stats", s.handleStats)
		r.Get("/health", s.handleHealth)
		r.Get("/docs", s.handleDocs)
		r.Get("/images/all", s.handleAllImages)
		r.Get("/images/list", s.handleImageList)
		r.Get("/images", s.handleImagesByDateRange)
		r.Route("/images/{id}", func(r chi.Router) {
			r.Get("/", s.handleGetImageByID)
			r.Get("/download", s.handleDownloadImage)
		})
	})

	// Root endpoint
	r.Get("/", s.handleRoot)
}

// handleStats возвращает статистику по изображениям
func (s *APIServer) handleStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.db.GetStats()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

// handleHealth проверяет здоровье сервиса
func (s *APIServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

// handleDocs возвращает документацию API в JSON формате
func (s *APIServer) handleDocs(w http.ResponseWriter, r *http.Request) {
	docs := map[string]interface{}{
		"service": "Satellite Image Downloader API",
		"version": "1.0.0",
		"endpoints": []map[string]interface{}{
			{
				"method":      "GET",
				"path":        "/api/stats",
				"description": "Get statistics about images",
				"example":     "curl http://localhost:8080/api/stats",
			},
			{
				"method":      "GET",
				"path":        "/api/health",
				"description": "Health check endpoint",
				"example":     "curl http://localhost:8080/api/health",
			},
			{
				"method":      "GET",
				"path":        "/api/images/all",
				"description": "Get all images with pagination",
				"parameters": []map[string]string{
					{"name": "page", "type": "integer", "default": "1", "description": "Page number"},
					{"name": "limit", "type": "integer", "default": "50", "description": "Items per page (max 1000)"},
				},
				"example": "curl \"http://localhost:8080/api/images/all?page=1&limit=20\"",
			},
			{
				"method":      "GET",
				"path":        "/api/images/list",
				"description": "Get simple image list (max 1000 items)",
				"example":     "curl http://localhost:8080/api/images/list",
			},
			{
				"method":      "GET",
				"path":        "/api/images",
				"description": "Get images by date range",
				"parameters": []map[string]string{
					{"name": "start", "type": "string", "required": "true", "description": "Start date (YYYY-MM-DD)"},
					{"name": "end", "type": "string", "required": "true", "description": "End date (YYYY-MM-DD)"},
				},
				"example": "curl \"http://localhost:8080/api/images?start=2024-01-01&end=2024-01-31\"",
			},
			{
				"method":      "GET",
				"path":        "/api/images/{id}",
				"description": "Get image metadata by ID",
				"parameters": []map[string]string{
					{"name": "id", "type": "integer", "required": "true", "description": "Image ID"},
				},
				"example": "curl http://localhost:8080/api/images/123",
			},
			{
				"method":      "GET",
				"path":        "/api/images/{id}/download",
				"description": "Download image file by ID",
				"parameters": []map[string]string{
					{"name": "id", "type": "integer", "required": "true", "description": "Image ID"},
				},
				"requirements": []string{
					"Image must have status 'downloaded'",
					"Yandex Disk path must be specified",
				},
				"example": "curl -O http://localhost:8080/api/images/123/download",
			},
		},
		"image_statuses": map[string]string{
			"downloaded": "Image successfully downloaded",
			"failed":     "Error downloading image",
			"skipped":    "Image already exists",
		},
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(docs)
}

// handleAllImages обрабатывает запрос на получение всех изображений с пагинацией
func (s *APIServer) handleAllImages(w http.ResponseWriter, r *http.Request) {
	// Parse pagination parameters
	limitStr := r.URL.Query().Get("limit")
	pageStr := r.URL.Query().Get("page")

	limit := 50 // default limit
	page := 1   // default page

	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 1000 {
			limit = l
		}
	}

	if pageStr != "" {
		if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
			page = p
		}
	}

	offset := (page - 1) * limit

	// Get total count
	total, err := s.db.GetTotalImagesCount()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Get images with pagination
	images, err := s.db.GetAllImages(limit, offset)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Convert to DTO
	imageResponses := models.ConvertSatelliteImagesToResponse(images)

	// Create paginated response
	totalPages := (total + limit - 1) / limit // ceil division
	if totalPages == 0 {
		totalPages = 1
	}

	paginatedResponse := models.PaginatedResponse{
		Total:       total,
		Page:        page,
		Limit:       limit,
		TotalPages:  totalPages,
		HasNext:     page < totalPages,
		HasPrevious: page > 1,
		Images:      imageResponses,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(paginatedResponse)
}

// handleImageList обрабатывает запрос на получение простого списка изображений
func (s *APIServer) handleImageList(w http.ResponseWriter, r *http.Request) {
	// Get all images with a reasonable limit
	images, err := s.db.GetAllImages(1000, 0) // Limit to 1000 images
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Convert to DTO
	imageResponses := models.ConvertSatelliteImagesToResponse(images)

	response := models.ImagesListResponse{
		Images: imageResponses,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// handleImagesByDateRange обрабатывает запрос на получение изображений по диапазону дат
func (s *APIServer) handleImagesByDateRange(w http.ResponseWriter, r *http.Request) {
	startDate := r.URL.Query().Get("start")
	endDate := r.URL.Query().Get("end")

	if startDate == "" || endDate == "" {
		http.Error(w, "start and end parameters are required", http.StatusBadRequest)
		return
	}

	start, err := time.Parse("2006-01-02", startDate)
	if err != nil {
		http.Error(w, "invalid start date format", http.StatusBadRequest)
		return
	}

	end, err := time.Parse("2006-01-02", endDate)
	if err != nil {
		http.Error(w, "invalid end date format", http.StatusBadRequest)
		return
	}

	images, err := s.db.GetImagesByDateRange(start, end)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Convert to DTO
	imageResponses := models.ConvertSatelliteImagesToResponse(images)

	response := models.ImagesListResponse{
		Images: imageResponses,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// handleGetImageByID обрабатывает запрос на получение изображения по ID
func (s *APIServer) handleGetImageByID(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "invalid image ID", http.StatusBadRequest)
		return
	}

	// Получаем метаданные изображения из базы данных
	image, err := s.db.GetImageByID(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	// Convert to DTO
	response := models.ConvertSatelliteImageToResponse(*image)

	// Добавляем URL для скачивания, если изображение доступно
	if image.Status == "downloaded" && image.YandexDiskPath != "" {
		response.DownloadURL = "/api/images/" + idStr + "/download"
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// handleDownloadImage обрабатывает запрос на скачивание файла изображения
func (s *APIServer) handleDownloadImage(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "invalid image ID", http.StatusBadRequest)
		return
	}

	// Получаем метаданные изображения из базы данных
	image, err := s.db.GetImageByID(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	// Проверяем, скачано ли изображение
	if image.Status != "downloaded" || image.YandexDiskPath == "" {
		http.Error(w, "image not available for download", http.StatusNotFound)
		return
	}

	// Скачиваем файл из Yandex Disk
	tempDir := os.TempDir()
	tempFile := filepath.Join(tempDir, image.FileName)

	if err := s.ydb.DownloadFile(image.YandexDiskPath, tempFile); err != nil {
		http.Error(w, "failed to download file: "+err.Error(), http.StatusInternalServerError)
		return
	}

	defer os.Remove(tempFile)

	// Отправляем файл клиенту
	w.Header().Set("Content-Disposition", "attachment; filename="+image.FileName)
	w.Header().Set("Content-Type", "application/octet-stream")

	// Открываем файл для чтения
	file, err := os.Open(tempFile)
	if err != nil {
		http.Error(w, "failed to open file: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer file.Close()

	// Копируем содержимое файла в ответ
	fileInfo, _ := file.Stat()
	http.ServeContent(w, r, image.FileName, fileInfo.ModTime(), file)
}

// handleRoot обрабатывает корневой запрос с документацией API
func (s *APIServer) handleRoot(w http.ResponseWriter, r *http.Request) {
	// Check if client wants JSON
	accept := r.Header.Get("Accept")
	if strings.Contains(accept, "application/json") {
		// Redirect to JSON docs
		http.Redirect(w, r, "/api/docs", http.StatusFound)
		return
	}

	// Serve HTML documentation
	htmlDocs := `
<!DOCTYPE html>
<html>
<head>
    <title>Satellite Image Downloader API</title>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <style>
        * { box-sizing: border-box; }
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; margin: 0; padding: 20px; background: #f5f5f5; color: #333; }
        .container { max-width: 1200px; margin: 0 auto; background: white; padding: 30px; border-radius: 10px; box-shadow: 0 2px 10px rgba(0,0,0,0.1); }
        h1 { color: #2c3e50; margin-top: 0; }
        h2 { color: #34495e; margin-top: 30px; padding-bottom: 10px; border-bottom: 2px solid #ecf0f1; }
        .api-list { display: grid; grid-template-columns: repeat(auto-fill, minmax(350px, 1fr)); gap: 20px; margin: 20px 0; }
        .api-card { background: #f8f9fa; border: 1px solid #dee2e6; border-radius: 8px; padding: 20px; transition: transform 0.2s; }
        .api-card:hover { transform: translateY(-2px); box-shadow: 0 4px 12px rgba(0,0,0,0.1); }
        .method { display: inline-block; padding: 4px 12px; border-radius: 4px; font-weight: bold; font-size: 12px; margin-right: 10px; }
        .get { background: #61affe; color: white; }
        .post { background: #49cc90; color: white; }
        .put { background: #fca130; color: white; }
        .delete { background: #f93e3e; color: white; }
        .path { font-family: 'Courier New', monospace; background: #1a1a1a; color: #fff; padding: 8px 12px; border-radius: 4px; margin: 10px 0; display: block; }
        .description { margin: 10px 0; color: #555; }
        .example { background: #e8f4f8; padding: 10px; border-radius: 4px; font-family: 'Courier New', monospace; font-size: 13px; margin-top: 10px; overflow-x: auto; }
        .param { color: #e74c3c; font-weight: bold; }
        .footer { margin-top: 40px; padding-top: 20px; border-top: 1px solid #eee; color: #7f8c8d; font-size: 14px; text-align: center; }
        .nav { display: flex; gap: 15px; margin-bottom: 30px; }
        .nav a { color: #3498db; text-decoration: none; padding: 8px 16px; border-radius: 4px; }
        .nav a:hover { background: #3498db; color: white; }
        @media (max-width: 768px) {
            .api-list { grid-template-columns: 1fr; }
            .container { padding: 15px; }
        }
    </style>
</head>
<body>
    <div class="container">
        <h1>🛰️ Satellite Image Downloader API</h1>
        <p>API для управления спутниковыми изображениями, загруженными в Yandex Disk.</p>

        <div class="nav">
            <a href="#endpoints">Эндпоинты</a>
            <a href="#examples">Примеры</a>
            <a href="/api/docs" target="_blank">JSON Документация</a>
            <a href="/api/health" target="_blank">Health Check</a>
        </div>

        <h2 id="endpoints">Основные эндпоинты</h2>
        <div class="api-list">

            <div class="api-card">
                <span class="method get">GET</span>
                <span class="path">/api/stats</span>
                <div class="description">Статистика по изображениям</div>
                <div class="example">curl http://localhost:8080/api/stats</div>
            </div>

            <div class="api-card">
                <span class="method get">GET</span>
                <span class="path">/api/health</span>
                <div class="description">Проверка здоровья сервиса</div>
                <div class="example">curl http://localhost:8080/api/health</div>
            </div>

            <div class="api-card">
                <span class="method get">GET</span>
                <span class="path">/api/images/all</span>
                <div class="description">Полный список с пагинацией</div>
                <div class="example">curl "http://localhost:8080/api/images/all?page=1&limit=20"</div>
                <div class="description"><span class="param">page</span> - страница, <span class="param">limit</span> - лимит</div>
            </div>

            <div class="api-card">
                <span class="method get">GET</span>
                <span class="path">/api/images/list</span>
                <div class="description">Простой список (до 1000)</div>
                <div class="example">curl http://localhost:8080/api/images/list</div>
            </div>

            <div class="api-card">
                <span class="method get">GET</span>
                <span class="path">/api/images</span>
                <div class="description">Изображения по датам</div>
                <div class="example">curl "http://localhost:8080/api/images?start=2024-01-01&end=2024-01-31"</div>
                <div class="description"><span class="param">start</span>, <span class="param">end</span> - даты</div>
            </div>

            <div class="api-card">
                <span class="method get">GET</span>
                <span class="path">/api/images/{id}</span>
                <div class="description">Метаданные по ID</div>
                <div class="example">curl http://localhost:8080/api/images/123</div>
            </div>

            <div class="api-card">
                <span class="method get">GET</span>
                <span class="path">/api/images/{id}/download</span>
                <div class="description">Скачать файл по ID</div>
                <div class="example">curl -O http://localhost:8080/api/images/123/download</div>
            </div>

        </div>

        <h2 id="examples">Примеры использования</h2>

        <h3>1. Получить статистику</h3>
        <div class="example">
curl -X GET "http://localhost:8080/api/stats" \
     -H "Accept: application/json"
        </div>

        <h3>2. Найти изображения за январь 2024</h3>
        <div class="example">
curl -X GET "http://localhost:8080/api/images?start=2024-01-01&end=2024-01-31" \
     -H "Accept: application/json"
        </div>

        <h3>3. Скачать изображение с ID 123</h3>
        <div class="example">
# Получить метаданные
curl "http://localhost:8080/api/images/123"

# Скачать файл
curl -O "http://localhost:8080/api/images/123/download"
        </div>

        <h3>4. Просмотреть все изображения с пагинацией</h3>
        <div class="example">
# Страница 1, 20 элементов
curl "http://localhost:8080/api/images/all?page=1&limit=20"

# Страница 2
curl "http://localhost:8080/api/images/all?page=2&limit=20"
        </div>

        <h2>Статусы изображений</h2>
        <ul>
            <li><strong>✅ downloaded</strong> - успешно загружено</li>
            <li><strong>❌ failed</strong> - ошибка при загрузке</li>
            <li><strong>⏭️ skipped</strong> - уже существует</li>
        </ul>

        <div class="footer">
            <p>Satellite Image Downloader API v1.0.0</p>
            <p>Для получения документации в JSON формате: <a href="/api/docs">/api/docs</a></p>
        </div>
    </div>
</body>
</html>
`

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(htmlDocs))
}

// func (s *APIServer) handleRoot(w http.ResponseWriter, r *http.Request) {
// 	// Check if client wants JSON
// 	accept := r.Header.Get("Accept")
// 	if strings.Contains(accept, "application/json") {
// 		// Redirect to JSON docs
// 		http.Redirect(w, r, "/api/docs", http.StatusFound)
// 		return
// 	}

// 	// Serve HTML documentation
// 	htmlDocs := `
// <!DOCTYPE html>
// <html>
// <head>
//    <title>Satellite Image Downloader API</title>
//    <meta charset="utf-8">
//    <meta name="viewport" content="width=device-width, initial-scale=1">
//    <style>
//        * { box-sizing: border-box; }
//        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; margin: 0; padding: 20px; background: #f5f5f5; color: #333; }
//        .container { max-width: 1200px; margin: 0 auto; background: white; padding: 30px; border-radius: 10px; box-shadow: 0 2px 10px rgba(0,0,0,0.1); }
//        h1 { color: #2c3e50; margin-top: 0; }
//        h2 { color: #34495e; margin-top: 30px; padding-bottom: 10px; border-bottom: 2px solid #ecf0f1; }
//        .api-list { display: grid; grid-template-columns: repeat(auto-fill, minmax(350px, 1fr)); gap: 20px; margin: 20px 0; }
//        .api-card { background: #f8f9fa; border: 1px solid #dee2e6; border-radius: 8px; padding: 20px; transition: transform 0.2s; }
//        .api-card:hover { transform: translateY(-2px); box-shadow: 0 4px 12px rgba(0,0,0,0.1); }
//        .method { display: inline-block; padding: 4px 12px; border-radius: 4px; font-weight: bold; font-size: 12px; margin-right: 10px; }
//        .get { background: #61affe; color: white; }
//        .post { background: #49cc90; color: white; }
//        .put { background: #fca130; color: white; }
//        .delete { background: #f93e3e; color: white; }
//        .path { font-family: 'Courier New', monospace; background: #1a1a1a; color: #fff; padding: 8px 12px; border-radius: 4px; margin: 10px 0; display: block; }
//        .description { margin: 10px 0; color: #555; }
//        .example { background: #e8f4f8; padding: 10px; border-radius: 4px; font-family: 'Courier New', monospace; font-size: 13px; margin-top: 10px; overflow-x: auto; }
//        .param { color: #e74c3c; font-weight: bold; }
//        .footer { margin-top: 40px; padding-top: 20px; border-top: 1px solid #eee; color: #7f8c8d; font-size: 14px; text-align: center; }
//        .nav { display: flex; gap: 15px; margin-bottom: 30px; }
//        .nav a { color: #3498db; text-decoration: none; padding: 8px 16px; border-radius: 4px; }
//        .nav a:hover { background: #3498db; color: white; }
//        @media (max-width: 768px) {
//            .api-list { grid-template-columns: 1fr; }
//            .container { padding: 15px; }
//        }
//    </style>
// </head>
// <body>
//    <div class="container">
//        <h1>🛰️ Satellite Image Downloader API</h1>
//        <p>API для управления спутниковыми изображениями, загруженными в Yandex Disk.</p>

//        <div class="nav">
//            <a href="#endpoints">Эндпоинты</a>
//            <a href="#examples">Примеры</a>
//            <a href="/api/docs" target="_blank">JSON Документация</a>
//            <a href="/api/health" target="_blank">Health Check</a>
//        </div>

//        <h2 id="endpoints">Основные эндпоинты</h2>
//        <div class="api-list">

//            <div class="api-card">
//                <span class="method get">GET</span>
//                <span class="path">/api/stats</span>
//                <div class="description">Статистика по изображениям</div>
//                <div class="example">curl http://localhost:8080/api/stats</div>
//            </div>

//            <div class="api-card">
//                <span class="method get">GET</span>
//                <span class="path">/api/health</span>
//                <div class="description">Проверка здоровья сервиса</div>
//                <div class="example">curl http://localhost:8080/api/health</div>
//            </div>

//            <div class="api-card">
//                <span class="method get">GET</span>
//                <span class="path">/api/images/all</span>
//                <div class="description">Полный список с пагинацией</div>
//                <div class="example">curl "http://localhost:8080/api/images/all?page=1&limit=20"</div>
//                <div class="description"><span class="param">page</span> - страница, <span class="param">limit</span> - лимит</div>
//            </div>

//            <div class="api-card">
//                <span class="method get">GET</span>
//                <span class="path">/api/images/list</span>
//                <div class="description">Простой список (до 1000)</div>
//                <div class="example">curl http://localhost:8080/api/images/list</div>
//            </div>

//            <div class="api-card">
//                <span class="method get">GET</span>
//                <span class="path">/api/images</span>
//                <div class="description">Изображения по датам</div>
//                <div class="example">curl "http://localhost:8080/api/images?start=2024-01-01&end=2024-01-31"</div>
//                <div class="description"><span class="param">start</span>, <span class="param">end</span> - даты</div>
//            </div>

//            <div class="api-card">
//                <span class="method get">GET</span>
//                <span class="path">/api/images/{id}</span>
//                <div class="description">Метаданные по ID</div>
//                <div class="example">curl http://localhost:8080/api/images/123</div>
//            </div>

//            <div class="api-card">
//                <span class="method get">GET</span>
//                <span class="path">/api/images/{id}/download</span>
//                <div class="description">Скачать файл по ID</div>
//                <div class="example">curl -O http://localhost:8080/api/images/123/download</div>
//            </div>

//        </div>

//        <h2 id="examples">Примеры использования</h2>

//        <h3>1. Получить статистику</h3>
//        <div class="example">
// curl -X GET "http://localhost:8080/api/stats" \
//     -H "Accept: application/json"
//        </div>

//        <h3>2. Найти изображения за январь 2024</h3>
//        <div class="example">
// curl -X GET "http://localhost:8080/api/images?start=2024-01-01&end=2024-01-31" \
//     -H "Accept: application/json"
//        </div>

//        <h3>3. Скачать изображение с ID 123</h3>
//        <div class="example">
// # Получить метаданные
// curl "http://localhost:8080/api/images/123"

// # Скачать файл
// curl -O "http://localhost:8080/api/images/123/download"
//        </div>

//        <h3>4. Просмотреть все изображения с пагинацией</h3>
//        <div class="example">
// # Страница 1, 20 элементов
// curl "http://localhost:8080/api/images/all?page=1&limit=20"

// # Страница 2
// curl "http://localhost:8080/api/images/all?page=2&limit=20"
//        </div>

//        <h2>Статусы изображений</h2>
//        <ul>
//            <li><strong>✅ downloaded</strong> - успешно загружено</li>
//            <li><strong>❌ failed</strong> - ошибка при загрузке</li>
//            <li><strong>⏭️ skipped</strong> - уже существует</li>
//        </ul>

//        <div class="footer">
//            <p>Satellite Image Downloader API v1.0.0</p>
//            <p>Для получения документации в JSON формате: <a href="/api/docs">/api/docs</a></p>
//        </div>
//    </div>
// </body>
// </html>
// `

// 	w.Header().Set("Content-Type", "text/html; charset=utf-8")
// 	w.Write([]byte(htmlDocs))
// }
