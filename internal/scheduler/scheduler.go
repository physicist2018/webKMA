package scheduler

import (
	"log"
	"time"

	"github.com/physicist2018/webkma/internal/config"
	"github.com/physicist2018/webkma/internal/downloader"

	"github.com/robfig/cron/v3"
)

type Scheduler struct {
	cron       *cron.Cron
	downloader *downloader.Downloader
	config     *config.Config
}

func NewScheduler(cfg *config.Config, d *downloader.Downloader) *Scheduler {
	return &Scheduler{
		cron:       cron.New(cron.WithSeconds()),
		downloader: d,
		config:     cfg,
	}
}

func (s *Scheduler) Start() error {
	// Run every 10 minutes
	_, err := s.cron.AddFunc("0 */10 * * * *", s.checkAndDownload)
	if err != nil {
		return err
	}

	s.cron.Start()
	log.Println("Scheduler started. Checking for new images every 10 minutes")

	// Run initial check immediately
	go s.checkAndDownload()

	return nil
}

func (s *Scheduler) Stop() {
	s.cron.Stop()
	log.Println("Scheduler stopped")
}

func (s *Scheduler) checkAndDownload() {
	log.Println("Starting scheduled check for new images...")

	// Calculate target time (current time minus 2 hours delay)
	targetTime := time.Now().UTC().Add(-s.config.TimeDelay)

	// Round down to nearest 10 minutes (since images are at 10-minute intervals)
	minutes := targetTime.Minute()
	roundedMinutes := (minutes / 10) * 10
	targetTime = time.Date(
		targetTime.Year(), targetTime.Month(), targetTime.Day(),
		targetTime.Hour(), roundedMinutes, 0, 0, time.UTC,
	)

	log.Printf("Checking for image at: %s", targetTime.Format("2006-01-02 15:04:05"))

	// Process the image
	if err := s.downloader.ProcessImage(targetTime); err != nil {
		log.Printf("Error processing image: %v", err)
	}

	// Also check previous time in case of missed images
	previousTime := targetTime.Add(-10 * time.Minute)
	log.Printf("Also checking previous time: %s", previousTime.Format("2006-01-02 15:04:05"))

	if err := s.downloader.ProcessImage(previousTime); err != nil {
		log.Printf("Error processing previous image: %v", err)
	}
}
