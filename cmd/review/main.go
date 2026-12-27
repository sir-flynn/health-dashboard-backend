// Command review prints recent sessions with every set and note, so the plan
// can be adjusted from what was written down. It only reads.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"

	"health-dashboard/internal/app"
	"health-dashboard/internal/repo"
	"health-dashboard/internal/run"
)

func main() {
	count := flag.Int("n", 6, "how many sessions to print")
	table := flag.String("table", os.Getenv("TABLE_NAME"), "DynamoDB table name")
	flag.Parse()
	if *table == "" {
		log.Fatal("set --table or TABLE_NAME")
	}
	ctx := context.Background()
	store, err := repo.NewDynamo(ctx, *table)
	if err != nil {
		log.Fatal(err)
	}
	sessions, err := store.ListSessions(ctx)
	if err != nil {
		log.Fatal(err)
	}
	history, err := store.LoadRuns(ctx)
	if err != nil && !errors.Is(err, repo.ErrNotFound) {
		log.Fatal(err)
	}
	for _, s := range sessions[:min(*count, len(sessions))] {
		fmt.Println(app.Review(s, sessions, run.Kept(history.Runs)))
	}
}
