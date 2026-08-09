package main

import (
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/xooshe/xoo/api/internal/bot"
	"github.com/xooshe/xoo/api/internal/db"
	"github.com/xooshe/xoo/api/internal/handlers"
	"github.com/xooshe/xoo/api/internal/notify"
)

func main() {
	_ = godotenv.Load()
	_ = godotenv.Load("../.env")

	addr := getenv("API_ADDR", ":8080")
	dbPath := getenv("DATABASE_PATH", "./data/xoo.db")
	botToken := os.Getenv("BOT_TOKEN")
	webAppURL := os.Getenv("WEBAPP_URL")
	cors := getenv("CORS_ORIGIN", "http://localhost:3000")
	devMode := strings.EqualFold(os.Getenv("DEV_MODE"), "true") || strings.EqualFold(os.Getenv("DEV_MODE"), "1")

	if botToken == "" && !devMode {
		log.Fatal("BOT_TOKEN is required (or set DEV_MODE=true for local UI testing)")
	}
	if botToken == "" {
		botToken = "dev-token"
	}

	store, err := db.Open(dbPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer store.Close()

	api := &handlers.API{
		Store:    store,
		BotToken: botToken,
		CORS:     cors,
		DevMode:  devMode,
	}

	botEnabled := webAppURL != "" && botToken != "dev-token"
	if botEnabled {
		client, err := bot.NewClient(botToken, webAppURL, store)
		if err != nil {
			log.Printf("bot client: %v (chat UX + reminders disabled)", err)
		} else {
			go notify.Start(store, client, time.Minute)
			go func() {
				log.Printf("starting telegram bot @%s (webapp=%s)", client.Username(), webAppURL)
				if err := bot.Run(client); err != nil {
					log.Printf("bot stopped: %v", err)
				}
			}()
		}
	} else {
		log.Printf("bot disabled (set BOT_TOKEN + WEBAPP_URL for chat UX + reminders)")
	}

	log.Printf("api listening on %s (dev_mode=%v)", addr, devMode)
	if err := http.ListenAndServe(addr, api.Router()); err != nil {
		log.Fatal(err)
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
