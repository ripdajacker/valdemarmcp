package main

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// liveClient (skipped with -short) exercises the full stack against the real API.
func liveClient(t *testing.T) *mcp.ClientSession {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test")
	}

	server := mcp.NewServer(&mcp.Implementation{Name: "valdemarsro-test", Version: "test"}, nil)
	registerTools(server, NewClient("", ""))

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "test"}, nil)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()

	// Run the server session in the background.
	srvDone := make(chan error, 1)
	go func() {
		srv, err := server.Connect(context.Background(), serverTransport, nil)
		if err != nil {
			srvDone <- err
			return
		}
		srvDone <- srv.Wait()
	}()

	ctx := context.Background()
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func callTool[A any](t *testing.T, session *mcp.ClientSession, name string, args map[string]any) A {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if res.IsError {
		msg := ""
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				msg += tc.Text + "\n"
			}
		}
		t.Fatalf("%s returned tool error: %s", name, msg)
	}
	var out A
	found := false
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			if err := jsonUnmarshalInto(tc.Text, &out); err == nil {
				found = true
				break
			}
		}
	}
	if !found {
		t.Fatalf("%s: no decodable JSON content (structured: %+v)", name, res.StructuredContent)
	}
	return out
}

func jsonUnmarshalInto(s string, v any) error { return json.Unmarshal([]byte(s), v) }

func TestListRecipesLive(t *testing.T) {
	session := liveClient(t)
	out := callTool[ListRecipesOut](t, session, "list_recipes", map[string]any{"page": 1})
	if len(out.Recipes) == 0 {
		t.Fatal("expected recipes on page 1")
	}
	if out.Pagination.Total < 100 {
		t.Errorf("unexpected total: %+v", out.Pagination)
	}
	t.Logf("total=%d first=%q", out.Pagination.Total, out.Recipes[0].Title)
}

func TestGetRecipeLive(t *testing.T) {
	session := liveClient(t)
	list := callTool[ListRecipesOut](t, session, "list_recipes", map[string]any{"page": 1})
	id := list.Recipes[0].ID
	recipe := callTool[FullRecipe](t, session, "get_recipe", map[string]any{"recipe_id": id})
	if recipe.Title == "" || len(recipe.Directions) == 0 || len(recipe.Ingredients) == 0 {
		t.Fatalf("incomplete recipe: %+v", recipe)
	}
	t.Logf("got recipe %q: %d steps, %d ingredients", recipe.Title, len(recipe.Directions), len(recipe.Ingredients))
}

func TestSearchLive(t *testing.T) {
	session := liveClient(t)
	out := callTool[SearchRecipesOut](t, session, "search_recipes", map[string]any{"search_term": "kylling"})
	if out.TotalMatches == 0 || len(out.Recipes) == 0 {
		t.Fatalf("expected search hits: %+v", out)
	}
	t.Logf("matches=%d first=%q", out.TotalMatches, out.Recipes[0].Title)
}

func TestSearchFiltersLive(t *testing.T) {
	session := liveClient(t)
	out := callTool[SearchFilters](t, session, "get_search_filters", map[string]any{})
	if len(out.Meal) == 0 || len(out.Duration) == 0 {
		t.Fatalf("expected filters: %+v", out)
	}
}

func TestFrontpageAndMore(t *testing.T) {
	session := liveClient(t)
	mods := callTool[FrontpageOut](t, session, "get_frontpage", map[string]any{})
	if len(mods.Modules) == 0 {
		t.Fatal("expected frontpage modules")
	}
	mps := callTool[MealplansOut](t, session, "get_mealplan_catalog", map[string]any{})
	if len(mps.MealPlans) == 0 {
		t.Fatal("expected mealplans")
	}
	ings := callTool[IngredientsOut](t, session, "list_ingredients", map[string]any{})
	if len(ings.Ingredients) == 0 {
		t.Fatal("expected ingredients")
	}
	info := callTool[InfoOut](t, session, "get_info", map[string]any{"section": "about"})
	if info.Text == "" {
		t.Fatal("expected about text")
	}
}

func TestSimilarRecipesLive(t *testing.T) {
	session := liveClient(t)
	list := callTool[ListRecipesOut](t, session, "list_recipes", map[string]any{"page": 1})
	out := callTool[SimilarRecipesOut](t, session, "get_similar_recipes", map[string]any{"recipe_id": list.Recipes[0].ID})
	if len(out.RecipeIDs) == 0 || len(out.Recipes) == 0 {
		t.Fatalf("expected similar recipes: %+v", out)
	}
}

func TestMain(m *testing.M) {
	// Allow CI to opt out of network tests entirely.
	if os.Getenv("SKIP_LIVE") == "1" {
		os.Setenv("SKIP_LIVE", "")
	}
	os.Exit(m.Run())
}
