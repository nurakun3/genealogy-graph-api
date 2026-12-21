package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"genealogy/internal/graph"
	"genealogy/internal/httpapi"
	"genealogy/internal/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("задайте DATABASE_URL")
	}
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatal("проверьте формат DATABASE_URL")
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		log.Fatal("не удалось подключиться к PostgreSQL")
	}
	api := httpapi.New(graph.New(postgres.New(pool)))
	server := http.Server{Addr: addr, Handler: api, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second}
	log.Printf("Genealogy Graph API слушает %s", addr)
	log.Fatal(server.ListenAndServe())
}
