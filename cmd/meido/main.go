package main

import (
	"context"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	"github.com/intrntsrfr/meido/internal/config"
	"github.com/intrntsrfr/meido/internal/database"
	"github.com/intrntsrfr/meido/internal/meido"
	"github.com/spf13/pflag"
)

func main() {
	path := pflag.String("config", "config.json", "path to Meido configuration")
	migrations := pflag.String("migrations", "", "run migrations from this directory before startup")
	help := pflag.BoolP("help", "h", false, "show this help message")
	pflag.Parse()
	if *help {
		pflag.Usage()
		return
	}

	cfg, err := config.Load(*path)
	if err != nil {
		log.Fatal("Failed to load configuration: ", err)
	}

	if *migrations != "" {
		db := cfg.DatabaseURL
		if !strings.HasPrefix(db, "postgres://") && !strings.HasPrefix(db, "postgresql://") {
			log.Fatal("Migrations require a PostgreSQL URL in db_url or DATABASE_URL")
		}

		log.Print("Running database migrations...")
		cmd := exec.Command("migrate", "--path", *migrations, "--database", db, "up")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			log.Fatal("Database migrations failed: ", err)
		}
	}

	db, err := database.NewPSQLDatabase(cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	bot, err := meido.New(cfg, db)
	if err != nil {
		log.Fatal(err)
	}
	if err := bot.Run(context.Background(), true); err != nil {
		log.Fatal(err)
	}
	defer bot.Close()

	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM)
	<-sc
}
