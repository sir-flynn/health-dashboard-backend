package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"
	_ "time/tzdata"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/awslabs/aws-lambda-go-api-proxy/httpadapter"

	"health-dashboard/internal/app"
	"health-dashboard/internal/httpapi"
	"health-dashboard/internal/repo"
)

func main() {
	ctx := context.Background()
	pin := os.Getenv("SITE_PIN")
	zone, err := time.LoadLocation(os.Getenv("TIME_ZONE")) // Empty means UTC.
	if err != nil {
		log.Fatal(err)
	}
	var store repo.Repo
	if os.Getenv("STORE") == "memory" {
		if pin == "" {
			pin = "local-dev"
		}
		mem := repo.NewMemory()
		if err := app.Seed(ctx, mem); err != nil {
			log.Fatal(err)
		}
		if os.Getenv("DEMO") != "" {
			if err := app.FillDemo(ctx, mem, zone, time.Now()); err != nil {
				log.Fatal(err)
			}
		}
		store = mem
	} else {
		if pin == "" {
			log.Fatal("SITE_PIN is required")
		}
		table := os.Getenv("TABLE_NAME")
		if table == "" {
			log.Fatal("TABLE_NAME is required")
		}
		d, err := repo.NewDynamo(ctx, table)
		if err != nil {
			log.Fatal(err)
		}
		store = d
	}
	handler := httpapi.New(app.New(store, zone), pin, os.Getenv("ORIGIN_SECRET"))
	if os.Getenv("AWS_LAMBDA_FUNCTION_NAME") != "" {
		lambda.Start(httpadapter.NewV2(handler).ProxyWithContext)
		return
	}
	addr := "127.0.0.1:8080" // Only this computer can reach it.
	if p := os.Getenv("PORT"); p != "" {
		addr = "127.0.0.1:" + p
	}
	log.Printf("health dashboard api on %s", addr)
	log.Fatal(http.ListenAndServe(addr, handler))
}
