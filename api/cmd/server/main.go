package main

import (
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/xooshe/xoo/api/internal/auth"
	"github.com/xooshe/xoo/api/internal/bot"
	"github.com/xooshe/xoo/api/internal/db"
	"github.com/xooshe/xoo/api/internal/handlers"
	"github.com/xooshe/xoo/api/internal/notify"
)

func main() {
	_ = godotenv.Load()
	_ = godotenv.Load("../.env")

	addr := getenv("API_ADDR", ":8080")
	dbURL := os.Getenv("DATABASE_URL")
	botToken := strings.TrimSpace(strings.TrimPrefix(os.Getenv("BOT_TOKEN"), "bot "))
	webAppURL := os.Getenv("WEBAPP_URL")
	cors := getenv("CORS_ORIGIN", "http://localhost:3000")
	devMode := envTruthy("DEV_MODE")
	authSecret := os.Getenv("AUTH_SECRET")
	wantBot, botFlagSet := envFlag("ENABLE_BOT")

	if dbURL == "" {
		log.Fatal("DATABASE_URL is required (e.g. postgres://xoo:xoo@localhost:5432/xoo?sslmode=disable)")
	}
	if authSecret == "" {
		if devMode {
			_ = os.Setenv("AUTH_SECRET", "dev-auth-secret-change-me")
			log.Printf("AUTH_SECRET unset; using insecure dev default")
		} else {
			log.Fatal("AUTH_SECRET is required")
		}
	}

	// Restricted (app-only) instances set ENABLE_BOT=false and may omit BOT_TOKEN.
	// Telegram instances share the same DB + AUTH_SECRET and run the bot/notify worker.
	appOnly := botFlagSet && !wantBot
	if botToken == "" && !devMode && !appOnly {
		log.Fatal("BOT_TOKEN is required (set ENABLE_BOT=false on the restricted app API, or DEV_MODE=true for local UI testing)")
	}
	if botToken == "" && devMode {
		botToken = "dev-token"
	}

	store, err := db.Open(dbURL)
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

	botEnabled := !appOnly && webAppURL != "" && botToken != "" && botToken != "dev-token"
	if botFlagSet && wantBot && !botEnabled {
		log.Fatal("ENABLE_BOT=true requires BOT_TOKEN and WEBAPP_URL")
	}
	role := "app"
	if botEnabled {
		role = "telegram"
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
		log.Printf("bot disabled (ENABLE_BOT=false or missing BOT_TOKEN/WEBAPP_URL; run a telegram instance for chat UX + reminders)")
	}

	log.Printf("api listening on %s (role=%s dev_mode=%v cors=%q webapp=%q bot=%s cookie_secure=%q)",
		addr, role, devMode, cors, webAppURL, auth.TokenFingerprint(botToken), os.Getenv("COOKIE_SECURE"))
	srv := &http.Server{
		Addr:              addr,
		Handler:           api.Router(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envTruthy(k string) bool {
	v, set := envFlag(k)
	return set && v
}

// envFlag parses 1/true/yes/on vs 0/false/no/off. Unset or empty → (false, false).
func envFlag(k string) (value, set bool) {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return false, false
	}
	switch strings.ToLower(v) {
	case "1", "true", "yes", "on":
		return true, true
	case "0", "false", "no", "off":
		return false, true
	default:
		return false, true
	}
}
