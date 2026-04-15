package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/jackc/pgx/v5"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	connstr := os.Getenv("PG_CONNECTION_STRING")
	if connstr == "" {
		slog.Error("PG_CONNECTION_STRING environment variable is required")
		os.Exit(1)
	}

	ctx := context.Background()

	token, err := getEntraToken(ctx)
	if err != nil {
		slog.Error("failed to get entra token", "error", err)
		os.Exit(1)
	}

	config, err := pgx.ParseConfig(connstr)
	if err != nil {
		slog.Error("failed to parse connection string", "error", err)
		os.Exit(1)
	}
	config.Password = token

	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		slog.Error("failed to connect to postgres", "error", err)
		os.Exit(1)
	}
	defer conn.Close(ctx)

	slog.Info("connected successfully")

	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := conn.Ping(r.Context()); err != nil {
			slog.Error("health check failed", "error", err)
			http.Error(w, "unhealthy", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, "ok")
	})

	slog.Info("starting health probe server", "port", 8080)
	if err := http.ListenAndServe(":8080", nil); err != nil {
		slog.Error("health probe server failed", "error", err)
		os.Exit(1)
	}
}

func getEntraToken(ctx context.Context) (string, error) {
	cred, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		return "", fmt.Errorf("creating credential: %w", err)
	}

	token, err := cred.GetToken(ctx, policy.TokenRequestOptions{
		Scopes: []string{"https://ossrdbms-aad.database.windows.net/.default"},
	})
	if err != nil {
		return "", fmt.Errorf("acquiring token: %w", err)
	}

	return token.Token, nil
}
