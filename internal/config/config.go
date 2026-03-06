package config

import (
	"time"
)

type Config struct {
	BaseURL            string
	ImagePathPattern   string
	CheckInterval      time.Duration
	TimeDelay          time.Duration
	DatabasePath       string
	YandexDiskBasePath string
}

func NewConfig() *Config {
	return &Config{
		BaseURL:            "https://www.kma.go.kr",
		ImagePathPattern:   "/w/repositary/image/sat/gk2a/EA/gk2a_ami_le2_adps_ea020lc_%s.thn.png",
		CheckInterval:      10 * time.Minute,
		TimeDelay:          2 * time.Hour,
		DatabasePath:       "./satellite_images.db",
		YandexDiskBasePath: "/disk/kma",
	}
}
