package main

import (
	"context"
	"flag"
	"log"
	"os"

	"health-dashboard/internal/app"
	"health-dashboard/internal/model"
	"health-dashboard/internal/repo"
	"health-dashboard/internal/seeddata"
)

func main() {
	file := flag.String("plan", "", "your own plan file, merged in when its version is higher than the stored one")
	force := flag.Bool("force", false, "replace the stored plan, including the weights training has moved")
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
	if err := seed(ctx, store, *file, *force); err != nil {
		log.Fatal(err)
	}
}

func seed(ctx context.Context, store repo.Repo, file string, force bool) error {
	if file == "" && !force {
		return app.Seed(ctx, store) // It leaves a stored plan alone.
	}
	plan, err := load(file)
	if err != nil {
		return err
	}
	stored, err := app.SavePlan(ctx, store, plan, force)
	if err != nil {
		return err
	}
	if stored {
		log.Printf("stored version %d of your plan", plan.Version)
	} else {
		log.Print("your plan is unchanged, because its version is not higher than the stored one")
	}
	return nil
}

func load(file string) (model.Programme, error) {
	if file == "" {
		return seeddata.Starter()
	}
	content, err := os.ReadFile(file)
	if err != nil {
		return model.Programme{}, err
	}
	return seeddata.Parse(content)
}
