package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"ledger/internal/cache"
	"ledger/internal/db"
	"ledger/internal/report"
	"ledger/internal/repository/pg"
	"ledger/internal/service"
)

func main() {
	from := flag.String("from", "", "report start date (YYYY-MM-DD)")
	to := flag.String("to", "", "report end date (YYYY-MM-DD)")
	flag.Parse()

	if err := run(*from, *to); err != nil {
		log.Fatal(err)
	}
}

func run(from, to string) error {
	reportRequested := from != "" || to != ""
	ctx := context.Background()
	if !reportRequested {
		return runGRPC(ctx)
	}
	start, err := time.Parse(time.DateOnly, from)
	if err != nil {
		return fmt.Errorf("invalid -from date, expected YYYY-MM-DD: %w", err)
	}
	end, err := time.Parse(time.DateOnly, to)
	if err != nil {
		return fmt.Errorf("invalid -to date, expected YYYY-MM-DD: %w", err)
	}

	pool, err := db.Open(ctx)
	if err != nil {
		return fmt.Errorf("Ledger startup failed: %w", err)
	}
	defer pool.Close()
	log.Print("Ledger connected to PostgreSQL")

	redis, err := cache.Open(ctx)
	if err != nil {
		log.Printf("Ledger Redis cache unavailable: %v", err)
	} else {
		defer redis.Close()
		log.Print("Ledger connected to Redis")
	}

	repository := pg.New(pool)
	reports := report.New(service.New(repository, repository, repository), redis)
	summary, err := reports.GetReportSummary(ctx, start, end)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(summary)
}
