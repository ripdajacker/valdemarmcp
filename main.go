// Command valdemarmcp is an MCP server exposing the public Valdemarsro.dk
// recipe catalog: recipes, search, filters, frontpage, ingredients and
// meal-plan catalog.
//
// It requires no credentials: it uses the read-only API token that ships with
// the official Valdemarsro app (see NOTES.md for the investigation).
//
// Environment variables:
//
//	VALDEMARSRO_BASE_URL   override API base (default https://www.valdemarsro.dk/api/v2/)
//	VALDEMARSRO_API_KEY    override API key (default: the app's public read token)
//
// Transport: MCP over stdio.
package main

import (
	"context"
	"log"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	client := NewClient(
		os.Getenv("VALDEMARSRO_BASE_URL"),
		os.Getenv("VALDEMARSRO_API_KEY"),
	)

	server := mcp.NewServer(&mcp.Implementation{
		Name:    "valdemarsro",
		Version: "0.1.0",
	}, nil)
	registerTools(server, client)

	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatalf("valdemarsro mcp: %v", err)
	}
}
