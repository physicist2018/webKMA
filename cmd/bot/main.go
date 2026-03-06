package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/joho/godotenv"
	"github.com/physicist2018/webkma/internal/models"
)

// Bot представляет телеграм бота для работы с API
type Bot struct {
	bot          *tgbotapi.BotAPI
	apiURL       string
	adminUserIDs []int64
}

// NewBot создает нового бота
func NewBot(token, apiURL string, adminUserIDs []int64) (*Bot, error) {
	bot, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		return nil, fmt.Errorf("failed to create bot: %w", err)
	}

	log.Printf("Authorized on account %s", bot.Self.UserName)

	return &Bot{
		bot:          bot,
		apiURL:       apiURL,
		adminUserIDs: adminUserIDs,
	}, nil
}

// Start запускает бота
func (b *Bot) Start() {
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := b.bot.GetUpdatesChan(u)

	for update := range updates {
		// Обработка паник в горутинах
		go func(update tgbotapi.Update) {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("PANIC in update handler: %v", r)
				}
			}()

			// Обрабатываем callback-запросы (нажатия на inline кнопки)
			if update.CallbackQuery != nil {
				b.handleCallbackQuery(update.CallbackQuery)
				return
			}

			if update.Message == nil {
				return
			}

			// Проверяем права доступа
			if !b.isUserAllowed(update.Message.From.ID) {
				b.sendMessage(update.Message.Chat.ID, "⛔ У вас нет доступа к этому боту.")
				return
			}

			// Обрабатываем команды
			if update.Message.IsCommand() {
				b.handleCommand(update.Message)
				return
			}

			// Обрабатываем обычные сообщения
			b.handleMessage(update.Message)
		}(update)
	}
}

// handleCallbackQuery обрабатывает нажатия на inline кнопки
func (b *Bot) handleCallbackQuery(callback *tgbotapi.CallbackQuery) {
	log.Printf("Callback query from user %d: %s", callback.From.ID, callback.Data)

	// Отвечаем на callback, чтобы убрать "часики" на кнопке
	callbackConfig := tgbotapi.NewCallback(callback.ID, "")
	b.bot.Request(callbackConfig)

	// Разбираем данные callback
	parts := strings.Split(callback.Data, ":")
	if len(parts) != 2 {
		log.Printf("Invalid callback data: %s", callback.Data)
		return
	}

	action := parts[0]
	idStr := parts[1]

	switch action {
	case "download":
		b.handleDownloadRequest(callback.Message.Chat.ID, idStr, callback.Message.MessageID)
	default:
		log.Printf("Unknown callback action: %s", action)
	}
}

// handleDownloadRequest обрабатывает запрос на скачивание изображения
func (b *Bot) handleDownloadRequest(chatID int64, idStr string, messageID int) {
	log.Printf("Handling download request for image %s in chat %d", idStr, chatID)

	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		log.Printf("Invalid image ID in callback: %s", idStr)
		b.sendMessage(chatID, "❌ Неверный ID изображения.")
		return
	}

	// Отправляем уведомление о начале загрузки
	editMsg := tgbotapi.NewEditMessageText(chatID, messageID, "⏳ Загружаем изображение...")
	b.bot.Send(editMsg)

	// Получаем информацию об изображении
	image, err := b.getImageByID(id)
	if err != nil {
		log.Printf("Error getting image %d for download: %v", id, err)
		editMsg.Text = "❌ Ошибка при получении информации об изображении."
		b.bot.Send(editMsg)
		return
	}

	// Проверяем, доступно ли изображение для скачивания
	if image.Status != "downloaded" || image.YandexDiskPath == "" {
		log.Printf("Image %d not available for download (Status=%s, Path=%s)",
			id, image.Status, image.YandexDiskPath)
		editMsg.Text = "❌ Изображение недоступно для скачивания."
		b.bot.Send(editMsg)
		return
	}

	// Формируем URL для скачивания
	downloadURL := fmt.Sprintf("%s/api/images/%d/download", b.apiURL, id)

	// Проверяем размер файла
	if image.FileSize > 50*1024*1024 { // 50 MB - лимит Telegram для ботов
		log.Printf("File too large (%d bytes), sending URL instead", image.FileSize)
		b.sendLargeFileToTelegram(chatID, image.FileName, downloadURL, messageID)
		return
	}

	// Скачиваем файл
	fileBytes, err := b.downloadFileFromAPI(id)
	if err != nil {
		log.Printf("Error downloading file for image %d: %v", id, err)

		// Пробуем альтернативный способ
		editMsg.Text = fmt.Sprintf("📎 Используйте прямую ссылку:\n%s", downloadURL)
		b.bot.Send(editMsg)
		return
	}

	// Отправляем файл в Telegram
	err = b.sendFileToTelegram(chatID, image.FileName, fileBytes, messageID)
	if err != nil {
		log.Printf("Error sending file to Telegram: %v", err)

		// Если не удалось отправить файл, отправляем ссылку
		editMsg.Text = fmt.Sprintf("❌ Не удалось отправить файл.\n\nИспользуйте прямую ссылку:\n%s", downloadURL)
		b.bot.Send(editMsg)
	}
}

// downloadFileFromAPI скачивает файл через API
func (b *Bot) downloadFileFromAPI(id int64) ([]byte, error) {
	url := fmt.Sprintf("%s/api/images/%d/download", b.apiURL, id)
	log.Printf("Downloading file from API: %s", url)

	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("не удалось подключиться к API: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		log.Printf("API returned status %d for download: %s", resp.StatusCode, string(body))
		return nil, fmt.Errorf("API вернул ошибку: статус %d", resp.StatusCode)
	}

	// Читаем файл в память
	fileBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("ошибка чтения файла: %v", err)
	}

	log.Printf("File downloaded successfully, size: %d bytes", len(fileBytes))
	return fileBytes, nil
}

// sendFileToTelegram отправляет файл в Telegram
func (b *Bot) sendFileToTelegram(chatID int64, fileName string, fileBytes []byte, originalMessageID int) error {
	log.Printf("Sending file %s to Telegram chat %d (%d bytes)", fileName, chatID, len(fileBytes))

	// Создаем файл для отправки
	file := tgbotapi.FileBytes{
		Name:  fileName,
		Bytes: fileBytes,
	}

	// Создаем сообщение с документом
	doc := tgbotapi.NewDocument(chatID, file)
	doc.Caption = fmt.Sprintf("✅ Файл успешно загружен: %s", fileName)

	// Отправляем документ
	_, err := b.bot.Send(doc)
	if err != nil {
		return fmt.Errorf("ошибка отправки файла: %v", err)
	}

	// Удаляем сообщение с кнопкой или обновляем его
	editMsg := tgbotapi.NewEditMessageText(chatID, originalMessageID, fmt.Sprintf("✅ Файл %s успешно отправлен!", fileName))
	b.bot.Send(editMsg)

	log.Printf("File sent successfully to chat %d", chatID)
	return nil
}

// isUserAllowed проверяет, имеет ли пользователь доступ к боту
func (b *Bot) isUserAllowed(userID int64) bool {
	// Если список администраторов пустой, разрешаем всем
	if len(b.adminUserIDs) == 0 {
		return true
	}

	if slices.Contains(b.adminUserIDs, userID) {
		return true
	}

	return false
}

// handleCommand обрабатывает команды бота
func (b *Bot) handleCommand(message *tgbotapi.Message) {
	switch message.Command() {
	case "start":
		b.handleStart(message)
	case "help":
		b.handleHelp(message)
	case "stats":
		b.handleStats(message)
	case "list":
		b.handleList(message)
	case "search":
		b.handleSearch(message)
	case "image":
		b.handleImage(message)
	case "status":
		b.handleStatus(message)
	default:
		b.sendMessage(message.Chat.ID, "❓ Неизвестная команда. Используйте /help для просмотра доступных команд.")
	}
}

// handleMessage обрабатывает обычные сообщения
func (b *Bot) handleMessage(message *tgbotapi.Message) {
	// Если сообщение содержит ID изображения (только цифры)
	if _, err := strconv.ParseInt(message.Text, 10, 64); err == nil {
		b.handleImageByID(message.Chat.ID, message.Text)
		return
	}

	// Если сообщение содержит даты в формате YYYY-MM-DD
	if strings.Contains(message.Text, "-") {
		parts := strings.Split(message.Text, " ")
		if len(parts) == 2 {
			b.handleSearchByDates(message.Chat.ID, parts[0], parts[1])
			return
		}
	}

	b.sendMessage(message.Chat.ID, "📝 Используйте команды:\n/help - справка\n/stats - статистика\n/list - список изображений\n/search - поиск по датам\n/image [id] - информация об изображении")
}

// handleStart обрабатывает команду /start
func (b *Bot) handleStart(message *tgbotapi.Message) {
	text := `🛰️ *Satellite Image Bot*

Привет! Я бот для работы со спутниковыми изображениями.

*Доступные команды:*
/help - Показать справку
/stats - Статистика изображений
/list - Список изображений (последние 10)
/search - Поиск изображений по датам
/image [id] - Информация об изображении
/status - Статус сервиса

*Примеры:*
• Напишите ID изображения (например: 123)
• Напишите две даты через пробел: 2024-01-01 2024-01-31
• Используйте команды из меню

*Быстрый старт:*
1. /stats - посмотреть статистику
2. /list - посмотреть последние изображения
3. Найти нужное изображение и использовать его ID`

	b.sendMessage(message.Chat.ID, text)
}

// handleHelp обрабатывает команду /help
func (b *Bot) handleHelp(message *tgbotapi.Message) {
	text := `📋 *Справка по командам*

*/start* - Начало работы с ботом
*/help* - Показать эту справку
*/stats* - Статистика по изображениям
*/list* - Список последних изображений (10 шт)
*/search* - Поиск изображений по датам
*/image [id]* - Информация об изображении по ID
*/status* - Проверка статуса сервиса

*Как использовать:*

1. *Получить статистику:* /stats
2. *Посмотреть список:* /list
3. *Найти по датам:* /search
   Затем введите даты в формате: YYYY-MM-DD YYYY-MM-DD
4. *Получить информацию об изображении:*
   • Используйте команду /image 123
   • Или просто напишите ID: 123
5. *Скачать изображение:* После получения информации об изображении, используйте кнопку "Скачать"

*Формат дат:* YYYY-MM-DD (например: 2024-01-15)

*Примеры:*
• 2024-01-01 2024-01-31
• 123
• /image 456`

	b.sendMessage(message.Chat.ID, text)
}

// handleStats обрабатывает команду /stats
func (b *Bot) handleStats(message *tgbotapi.Message) {
	log.Printf("Handling /stats command from user %d", message.From.ID)

	stats, err := b.getStats()
	if err != nil {
		log.Printf("Error getting stats for user %d: %v", message.From.ID, err)
		b.sendMessage(message.Chat.ID, fmt.Sprintf("❌ Ошибка при получении статистики: %v", err))
		return
	}

	log.Printf("Stats retrieved successfully: Total=%d, Downloaded=%d, Failed=%d",
		stats.TotalImages, stats.Downloaded, stats.Failed)

	var latestInfo string
	if stats.LatestImage != nil {
		latestInfo = fmt.Sprintf(`
*Последнее изображение:*
Дата: %v
Файл: %v
Загружено: %v`,
			formatDate(stats.LatestImage.ImageDate.Format(time.RFC3339)),
			stats.LatestImage.FileName,
			formatDate(stats.LatestImage.DownloadedAt.Format(time.RFC3339)),
		)
	} else {
		latestInfo = "*Последнее изображение:* Нет данных"
	}

	text := fmt.Sprintf(`📊 *Статистика изображений*

*Всего изображений:* %v
*Загружено успешно:* %v
*С ошибками:* %v

%s`,
		stats.TotalImages,
		stats.Downloaded,
		stats.Failed,
		latestInfo,
	)

	log.Printf("Sending stats message to user %d", message.From.ID)
	b.sendMessage(message.Chat.ID, text)
}

// handleList обрабатывает команду /list
func (b *Bot) handleList(message *tgbotapi.Message) {
	imagesResponse, err := b.getImagesList()
	if err != nil {
		b.sendMessage(message.Chat.ID, fmt.Sprintf("❌ Ошибка при получении списка: %v", err))
		return
	}

	images := imagesResponse.Images
	if len(images) == 0 {
		b.sendMessage(message.Chat.ID, "📭 Нет доступных изображений")
		return
	}

	var text strings.Builder
	text.WriteString("📋 *Последние изображения*\n\n")

	for i, img := range images {
		if i >= 10 { // Ограничиваем 10 изображениями
			break
		}

		text.WriteString(fmt.Sprintf("*ID:* %v\n", img.ID))
		text.WriteString(fmt.Sprintf("*Дата:* %v\n", formatDate(img.ImageDate.Format(time.RFC3339))))
		text.WriteString(fmt.Sprintf("*Файл:* %v\n", img.FileName))
		text.WriteString(fmt.Sprintf("*Статус:* %v\n\n", getStatusEmoji(img.Status)))
	}

	text.WriteString("📝 *Используйте:*\n")
	text.WriteString("• Напишите ID для подробной информации\n")
	text.WriteString("• Используйте /search для поиска по датам")

	b.sendMessage(message.Chat.ID, text.String())
}

// handleSearch обрабатывает команду /search
func (b *Bot) handleSearch(message *tgbotapi.Message) {
	b.sendMessage(message.Chat.ID, "🔍 *Поиск изображений по датам*\n\nВведите начальную и конечную даты в формате:\nYYYY-MM-DD YYYY-MM-DD\n\n*Пример:*\n2024-01-01 2024-01-31")
}

// handleImage обрабатывает команду /image
func (b *Bot) handleImage(message *tgbotapi.Message) {
	args := message.CommandArguments()
	if args == "" {
		b.sendMessage(message.Chat.ID, "📝 *Использование:*\n/image [id]\n\n*Пример:*\n/image 123\n\nИли просто напишите ID изображения")
		return
	}

	b.handleImageByID(message.Chat.ID, args)
}

// handleImageByID обрабатывает получение информации об изображении по ID
func (b *Bot) handleImageByID(chatID int64, idStr string) {
	log.Printf("Handling image request for ID %s in chat %d", idStr, chatID)

	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		log.Printf("Invalid image ID format: %s", idStr)
		b.sendMessage(chatID, "❌ Неверный формат ID. Используйте только цифры.")
		return
	}

	image, err := b.getImageByID(id)
	if err != nil {
		log.Printf("Error getting image %d: %v", id, err)
		if strings.Contains(err.Error(), "not found") {
			b.sendMessage(chatID, fmt.Sprintf("❌ Изображение с ID %v не найдено", id))
		} else {
			b.sendMessage(chatID, fmt.Sprintf("❌ Ошибка при получении изображения: %v", err))
		}
		return
	}

	log.Printf("Image retrieved: ID=%d, FileName=%s, Status=%s",
		image.ID, image.FileName, image.Status)

	// Проверяем nil значения перед форматированием
	var imageDateStr, downloadedAtStr, yandexPath string

	if !image.ImageDate.IsZero() {
		imageDateStr = formatDate(image.ImageDate.Format(time.RFC3339))
	} else {
		imageDateStr = "Нет данных"
	}

	if !image.DownloadedAt.IsZero() {
		downloadedAtStr = formatDate(image.DownloadedAt.Format(time.RFC3339))
	} else {
		downloadedAtStr = "Нет данных"
	}

	if image.YandexDiskPath != "" {
		yandexPath = image.YandexDiskPath
	} else {
		yandexPath = "Не указан"
	}

	text := fmt.Sprintf(`🛰️ *Изображение #%v*

*Дата съемки:* %v
*Файл:* %v
*Размер:* %v
*Загружено:* %v
*Статус:* %v
*Путь в Yandex Disk:* %v`,
		image.ID,
		imageDateStr,
		image.FileName,
		formatFileSize(image.FileSize),
		downloadedAtStr,
		getStatusEmoji(image.Status),
		yandexPath,
	)

	if image.ErrorMessage != "" {
		text += fmt.Sprintf("\n*Ошибка:* %v", image.ErrorMessage)
	}

	log.Printf("Sending image info to chat %d", chatID)

	// Создаем сообщение
	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = "Markdown"

	// Добавляем callback кнопку для скачивания, если изображение доступно
	if image.Status == "downloaded" && image.YandexDiskPath != "" {
		log.Printf("Adding download callback button for image %d", image.ID)

		// Создаем inline клавиатуру с callback кнопкой
		keyboard := tgbotapi.NewInlineKeyboardMarkup(
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("⬇️ Скачать в Telegram", fmt.Sprintf("download:%d", image.ID)),
			),
		)
		msg.ReplyMarkup = keyboard
	} else {
		log.Printf("Image %d not available for download (Status=%s, Path=%s)",
			image.ID, image.Status, image.YandexDiskPath)

		// Если изображение не доступно для скачивания, но есть URL, показываем ссылку
		if image.DownloadURL != "" {
			downloadURL := image.DownloadURL
			if !strings.HasPrefix(downloadURL, "http") {
				downloadURL = b.apiURL + downloadURL
			}

			keyboard := tgbotapi.NewInlineKeyboardMarkup(
				tgbotapi.NewInlineKeyboardRow(
					tgbotapi.NewInlineKeyboardButtonURL("🌐 Открыть в браузере", downloadURL),
				),
			)
			msg.ReplyMarkup = keyboard
		}
	}

	// Отправляем сообщение и логируем результат
	sentMsg, err := b.bot.Send(msg)
	if err != nil {
		log.Printf("Error sending image info to chat %d: %v", chatID, err)

		// Пробуем отправить без Markdown
		msg.ParseMode = ""
		msg.Text = "Информация об изображении:\n\n" +
			strings.ReplaceAll(text, "*", "")

		if _, err2 := b.bot.Send(msg); err2 != nil {
			log.Printf("Error sending fallback message to chat %d: %v", chatID, err2)
		}
	} else {
		log.Printf("Image info sent successfully to chat %d, message ID: %d",
			chatID, sentMsg.MessageID)
	}
}

// downloadFileDirectly пытается скачать файл напрямую через API
func (b *Bot) downloadFileDirectly(id int64) ([]byte, error) {
	// Сначала получаем информацию об изображении
	_, err := b.getImageByID(id)
	if err != nil {
		return nil, err
	}

	// Пробуем скачать через прямое обращение к API
	client := &http.Client{
		Timeout: 5 * time.Minute, // Увеличиваем таймаут для больших файлов
	}

	// Формируем URL для скачивания через API
	url := fmt.Sprintf("%s/api/images/%d/download", b.apiURL, id)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP статус: %d", resp.StatusCode)
	}

	// Читаем файл в память (осторожно с большими файлами!)
	var buf bytes.Buffer
	_, err = io.Copy(&buf, resp.Body)
	if err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// sendLargeFileToTelegram отправляет большие файлы по частям или альтернативным способом
func (b *Bot) sendLargeFileToTelegram(chatID int64, fileName string, fileURL string, messageID int) error {
	log.Printf("Sending large file %s via URL to chat %d", fileName, chatID)

	// Для больших файлов отправляем ссылку
	editMsg := tgbotapi.NewEditMessageText(chatID, messageID,
		fmt.Sprintf("📁 Файл слишком большой для отправки в Telegram\n\nИспользуйте прямую ссылку:\n%s", fileURL))
	_, err := b.bot.Send(editMsg)

	if err != nil {
		return err
	}

	return nil
}

// handleStatus обрабатывает команду /status
func (b *Bot) handleStatus(message *tgbotapi.Message) {
	status, err := b.getHealthStatus()
	if err != nil {
		b.sendMessage(message.Chat.ID, fmt.Sprintf("❌ Ошибка при проверке статуса: %v", err))
		return
	}

	if status == "OK" {
		b.sendMessage(message.Chat.ID, "✅ *Сервис работает нормально*\n\nВсе системы функционируют в штатном режиме.")
	} else {
		b.sendMessage(message.Chat.ID, "⚠️ *Проблемы с сервисом*\n\nСервис может работать некорректно.")
	}
}

// handleSearchByDates обрабатывает поиск изображений по датам
func (b *Bot) handleSearchByDates(chatID int64, startDate, endDate string) {
	imagesResponse, err := b.getImagesByDateRange(startDate, endDate)
	if err != nil {
		b.sendMessage(chatID, fmt.Sprintf("❌ Ошибка при поиске: %v", err))
		return
	}

	images := imagesResponse.Images
	if len(images) == 0 {
		b.sendMessage(chatID, fmt.Sprintf("📭 Не найдено изображений за период:\n%s - %s", startDate, endDate))
		return
	}

	var text strings.Builder
	text.WriteString(fmt.Sprintf("🔍 *Найдено изображений: %v*\n\n", len(images)))

	for i, img := range images {
		if i >= 20 { // Ограничиваем 20 изображениями в ответе
			text.WriteString(fmt.Sprintf("\n... и еще %v изображений", len(images)-20))
			break
		}

		text.WriteString(fmt.Sprintf("*ID:* %v\n", img.ID))
		text.WriteString(fmt.Sprintf("*Дата:* %v\n", formatDate(img.ImageDate.Format(time.RFC3339))))
		text.WriteString(fmt.Sprintf("*Файл:* %v\n", img.FileName))
		text.WriteString(fmt.Sprintf("*Статус:* %v\n\n", getStatusEmoji(img.Status)))
	}

	text.WriteString("📝 *Используйте ID для получения подробной информации*")

	b.sendMessage(chatID, text.String())
}

// Вспомогательные методы для работы с API

func (b *Bot) getStats() (*models.StatsResponse, error) {
	url := fmt.Sprintf("%s/api/stats", b.apiURL)
	log.Printf("Requesting stats from API: %s", url)

	resp, err := http.Get(url)
	if err != nil {
		log.Printf("HTTP error getting stats: %v", err)
		return nil, fmt.Errorf("не удалось подключиться к API: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		log.Printf("API returned status %d: %s", resp.StatusCode, string(body))
		return nil, fmt.Errorf("API вернул ошибку: статус %d", resp.StatusCode)
	}

	var stats models.StatsResponse
	if err := json.NewDecoder(resp.Body).Decode(&stats); err != nil {
		log.Printf("JSON decode error: %v", err)
		return nil, fmt.Errorf("ошибка разбора ответа API: %v", err)
	}

	log.Printf("Stats parsed successfully: %+v", stats)
	return &stats, nil
}

func (b *Bot) getImagesList() (*models.ImagesListResponse, error) {
	resp, err := http.Get(fmt.Sprintf("%s/api/images/list", b.apiURL))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var images models.ImagesListResponse
	if err := json.NewDecoder(resp.Body).Decode(&images); err != nil {
		return nil, err
	}

	return &images, nil
}

func (b *Bot) getImageByID(id int64) (*models.ImageResponse, error) {
	resp, err := http.Get(fmt.Sprintf("%s/api/images/%v", b.apiURL, id))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == 404 {
		return nil, fmt.Errorf("image not found")
	}

	var image models.ImageResponse
	if err := json.NewDecoder(resp.Body).Decode(&image); err != nil {
		return nil, err
	}

	return &image, nil
}

func (b *Bot) getImagesByDateRange(startDate, endDate string) (*models.ImagesListResponse, error) {
	url := fmt.Sprintf("%s/api/images?start=%s&end=%s", b.apiURL, startDate, endDate)
	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var images models.ImagesListResponse
	if err := json.NewDecoder(resp.Body).Decode(&images); err != nil {
		return nil, err
	}

	return &images, nil
}

func (b *Bot) getHealthStatus() (string, error) {
	resp, err := http.Get(fmt.Sprintf("%s/api/health", b.apiURL))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	return string(body), nil
}

// Вспомогательные функции форматирования

func formatDate(dateStr string) string {
	if dateStr == "" {
		return "Нет данных"
	}

	t, err := time.Parse(time.RFC3339, dateStr)
	if err != nil {
		log.Printf("Error parsing date %s: %v", dateStr, err)
		return dateStr
	}
	return t.Format("02.01.2006 15:04")
}

func formatFileSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func getStatusEmoji(status string) string {
	switch status {
	case "downloaded":
		return "✅ downloaded"
	case "failed":
		return "❌ failed"
	case "skipped":
		return "⏭️ skipped"
	default:
		return status
	}
}

func (b *Bot) sendMessage(chatID int64, text string) {
	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = "Markdown"

	// Отправляем сообщение и логируем ошибку
	sentMsg, err := b.bot.Send(msg)
	if err != nil {
		log.Printf("Error sending message to chat %d: %v", chatID, err)

		// Пробуем отправить без Markdown, если есть ошибка форматирования
		msg.ParseMode = ""
		msg.Text = "Произошла ошибка при форматировании сообщения. Вот текст без форматирования:\n\n" +
			strings.ReplaceAll(text, "*", "")

		if _, err2 := b.bot.Send(msg); err2 != nil {
			log.Printf("Error sending fallback message to chat %d: %v", chatID, err2)
		}
	} else {
		log.Printf("Message sent successfully to chat %d, message ID: %d", chatID, sentMsg.MessageID)
	}
}

func main() {
	// Загружаем переменные окружения
	if err := godotenv.Load(); err != nil {
		log.Printf("Warning: Error loading .env file: %v", err)
	}

	// Получаем токен бота
	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	if token == "" {
		log.Fatal("TELEGRAM_BOT_TOKEN environment variable is not set")
	}

	// URL API сервера
	apiURL := os.Getenv("API_URL")
	if apiURL == "" {
		apiURL = "http://localhost:8080"
		log.Printf("Using default API URL: %s", apiURL)
	}

	// Получаем список администраторов
	var adminUserIDs []int64
	if adminIDs := os.Getenv("TELEGRAM_ADMIN_IDS"); adminIDs != "" {
		ids := strings.Split(adminIDs, ",")
		for _, idStr := range ids {
			if id, err := strconv.ParseInt(idStr, 10, 64); err == nil {
				adminUserIDs = append(adminUserIDs, id)
			}
		}
	}

	// Создаем бота
	bot, err := NewBot(token, apiURL, adminUserIDs)
	if err != nil {
		log.Fatal(err)
	}

	log.Println("Bot started successfully!")
	bot.Start()
}
