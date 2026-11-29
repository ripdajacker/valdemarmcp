package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ---- Output DTOs -----------------------------------------------------------

type RecipeSummary struct {
	ID          int      `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	URL         string   `json:"url,omitempty"`
	Media       string   `json:"media,omitempty"`
	Categories  []string `json:"categories,omitempty"`
	Premium     bool     `json:"premium"`
	CreatedAt   string   `json:"created_at,omitempty"`
	UpdatedAt   string   `json:"updated_at,omitempty"`
}

type IngredientLine struct {
	Amount string `json:"amount,omitempty"` // e.g. "100" or "2"
	Unit   string `json:"unit,omitempty"`   // e.g. "g", "spsk"
	Name   string `json:"name"`             // ingredient name
	Note   string `json:"note,omitempty"`   // preparation note, e.g. "finthakket"
	IsHead bool   `json:"is_heading,omitempty"`
}

type FullRecipe struct {
	ID              int             `json:"id"`
	Title           string          `json:"title"`
	Description     string          `json:"description,omitempty"`
	Directions      []string        `json:"directions"`       // plain-text steps/paragraphs
	Ingredients     []IngredientLine `json:"ingredients"`
	URL             string          `json:"url,omitempty"`
	PrintURL        string          `json:"print_url,omitempty"`
	Media           string          `json:"media,omitempty"`
	Categories      []string        `json:"categories,omitempty"`
	Servings        string          `json:"servings,omitempty"`    // e.g. "16 stk."
	WorkTime        string          `json:"work_time,omitempty"`   // minutes
	TotalTime       string          `json:"total_time,omitempty"`  // minutes
	ShelfLife       string          `json:"shelf_life,omitempty"`
	Storage         string          `json:"storage,omitempty"`
	Freezable       *bool           `json:"freezable,omitempty"`
	Nutrition       *Nutrients      `json:"nutrition_per_serving,omitempty"`
	Related         []Related       `json:"related,omitempty"`
	Suggestions     []int           `json:"suggestions,omitempty"`
	Premium         bool            `json:"premium"`
	CreatedAt       string          `json:"created_at,omitempty"`
	UpdatedAt       string          `json:"updated_at,omitempty"`
}

type PaginationOut struct {
	Total    int  `json:"total"`
	Page     int  `json:"page"`
	MaxPages int  `json:"max_pages"`
	PerPage  int  `json:"per_page"`
	HasNext  bool `json:"has_next"`
}

// ---- Helpers ---------------------------------------------------------------

var tagRE = regexp.MustCompile(`<[^>]*>`)

// htmlToText converts the HTML-ish directions/info content to plain text,
// preserving paragraph breaks.
func htmlToText(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = tagRE.ReplaceAllString(line, "")
		line = html.UnescapeString(line)
		line = strings.Join(strings.Fields(line), " ")
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func cleanText(s string) string {
	return strings.TrimSpace(html.UnescapeString(strings.ReplaceAll(s, "\r\n", "\n")))
}

func summarize(r *Recipe) RecipeSummary {
	cats := make([]string, 0, len(r.Categories))
	for _, c := range r.Categories {
		cats = append(cats, c.Name)
	}
	desc := cleanText(r.Description)
	if len(desc) > 300 {
		desc = desc[:300] + "…"
	}
	return RecipeSummary{
		ID:          r.RecipeID,
		Title:       r.Title,
		Description: desc,
		URL:         r.URL,
		Media:       r.Media,
		Categories:  cats,
		Premium:     r.Premium,
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
	}
}

func toFullRecipe(r *Recipe) *FullRecipe {
	out := &FullRecipe{
		ID:          r.RecipeID,
		Title:       r.Title,
		Description: cleanText(r.Description),
		URL:         r.URL,
		PrintURL:    r.PrintURL,
		Media:       r.Media,
		Categories:  nil,
		Suggestions: r.Suggestions,
		Premium:     r.Premium,
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
	}
	out.Directions = htmlToText(r.Directions)
	out.Ingredients = make([]IngredientLine, 0, len(r.Ingredients))
	for _, ing := range r.Ingredients {
		line := IngredientLine{IsHead: ing.IsHeading}
		if ing.Amount != nil && *ing.Amount != 0 {
			line.Amount = strings.TrimRight(strings.TrimRight(fmt.Sprintf("%g", *ing.Amount), "0"), ".")
		}
		line.Unit = ing.Unit
		line.Note = cleanText(ing.Text)
		if ing.Ingredient != nil {
			line.Name = ing.Ingredient.Name
		} else {
			line.Name = line.Note
			line.Note = ""
		}
		out.Ingredients = append(out.Ingredients, line)
	}
	if len(r.Categories) > 0 {
		out.Categories = make([]string, 0, len(r.Categories))
		for _, c := range r.Categories {
			out.Categories = append(out.Categories, c.Name)
		}
	}
	if f := r.Fields; f != nil {
		if f.Servings != nil {
			out.Servings = strings.TrimSpace(f.Servings.Antal.String() + " " + f.Servings.Unit)
		}
		if f.Time != nil {
			out.WorkTime = f.Time.WorkTime
			out.TotalTime = f.Time.Total
		}
		out.ShelfLife = cleanText(f.ShelfLife)
		out.Storage = cleanText(f.Storage)
		out.Freezable = &f.Freezable
	}
	if r.Nutrition != nil {
		out.Nutrition = r.Nutrition.PerServing
	}
	return out
}

// ---- Tool inputs / outputs -------------------------------------------------

type ListRecipesIn struct {
	Page     *int   `json:"page,omitempty" jsonschema:"page number, starting at 1 (default 1; 100 recipes per page)"`
	FromDate string `json:"fromdate,omitempty" jsonschema:"only recipes updated on/after this date, format YYYY-MM-DD (used to check for new recipes)"`
}

type ListRecipesOut struct {
	Recipes    []RecipeSummary `json:"recipes"`
	Pagination PaginationOut   `json:"pagination"`
}

type GetRecipeIn struct {
	RecipeID int `json:"recipe_id" jsonschema:"numeric recipe id (from search_recipes or list_recipes)"`
}

type SearchRecipesIn struct {
	SearchTerm          string   `json:"search_term,omitempty" jsonschema:"free-text search, e.g. 'kylling'"`
	TermIDs             []any    `json:"term_ids,omitempty" jsonschema:"filter tag ids or duration strings (e.g. 3705 for 'Aftensmad', 'duration_0' for 0-20 min). Get valid values from get_search_filters"`
	IngredientIDs       []int    `json:"ingredient_ids,omitempty" jsonschema:"restrict to recipes containing these ingredient ids (from list_ingredients)"`
	MaxKcalPerPerson    *int     `json:"max_kcal_per_person,omitempty" jsonschema:"maximum kcal per serving"`
	MinProteinPerPerson *int     `json:"min_protein_per_person,omitempty" jsonschema:"minimum grams of protein per serving"`
	Limit               *int     `json:"limit,omitempty" jsonschema:"max recipes to return with details (default 12, max 25). Search matches many more ids; use list ids to page through"`
}

type SearchRecipesOut struct {
	TotalMatches int             `json:"total_matches"`
	Recipes      []RecipeSummary `json:"recipes"`
}

type RecipeIDIn struct {
	RecipeID int `json:"recipe_id" jsonschema:"numeric recipe id"`
}

type SimilarRecipesOut struct {
	RecipeIDs []int           `json:"recipe_ids"`
	Recipes   []RecipeSummary `json:"recipes"`
}

// MCP structuredContent must be a JSON record, so array outputs are wrapped.

type MealplansOut struct {
	MealPlans []MealPlanDescriptor `json:"mealplans"`
}

type IngredientsOut struct {
	Ingredients []Ingredient `json:"ingredients"`
	Page        int          `json:"page"`
	MaxPages    int          `json:"max_pages,omitempty"`
}

type FrontpageOut struct {
	Modules []FrontpageModuleOut `json:"modules"`
}

type PageIn struct {
	Page *int `json:"page,omitempty" jsonschema:"page number, starting at 1"`
}

type GetInfoIn struct {
	Section string `json:"section" jsonschema:"one of: about, goodtoknow, terms"`
}

type InfoOut struct {
	Title string `json:"title,omitempty"`
	Text  string `json:"text"`
	Image string `json:"image,omitempty"`
}

// EmptyIn is used by tools that take no arguments.
type EmptyIn struct{}

// ---- Tool registration -----------------------------------------------------

const toolLimit = 25

func registerTools(s *mcp.Server, c *Client) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_recipes",
		Description: "Browse the Valdemarsro recipe catalog, 100 recipes per page, newest first. Returns summaries; fetch full recipes with get_recipe.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in ListRecipesIn) (*mcp.CallToolResult, ListRecipesOut, error) {
		page := 1
		if in.Page != nil && *in.Page > 0 {
			page = *in.Page
		}
		recipes, p, err := c.RecipePage(ctx, page, in.FromDate)
		if err != nil {
			return nil, ListRecipesOut{}, err
		}
		out := ListRecipesOut{Recipes: make([]RecipeSummary, 0, len(recipes)), Pagination: PaginationOut{Page: page}}
		if p != nil {
			out.Pagination = PaginationOut{Total: p.Total, Page: p.Page, MaxPages: p.MaxPages, PerPage: p.PerPage, HasNext: p.Urls.Next != nil}
		}
		for i := range recipes {
			out.Recipes = append(out.Recipes, summarize(&recipes[i]))
		}
		return nil, out, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_recipe",
		Description: "Get one full Valdemarsro recipe: ingredients, step-by-step directions (plain text), times, servings, nutrition per serving and links.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in GetRecipeIn) (*mcp.CallToolResult, *FullRecipe, error) {
		r, err := c.Recipe(ctx, in.RecipeID)
		if err != nil {
			return nil, nil, err
		}
		return nil, toFullRecipe(r), nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "search_recipes",
		Description: "Search the Valdemarsro catalog by free text and/or filters (meal type, season, duration, theme, special diet, ingredients). Returns matching recipe summaries. Full-text matches use the site's own index in Danish.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in SearchRecipesIn) (*mcp.CallToolResult, SearchRecipesOut, error) {
		limit := 12
		if in.Limit != nil {
			limit = *in.Limit
			if limit > toolLimit {
				limit = toolLimit
			}
			if limit < 1 {
				limit = 1
			}
		}
		body := SearchRequestBody{
			SearchTerm:          in.SearchTerm,
			Terms:               in.TermIDs,
			Ingredients:         in.IngredientIDs,
			MaxKcalPerPerson:    in.MaxKcalPerPerson,
			MinProteinPerPerson: in.MinProteinPerPerson,
		}
		ids, err := c.Search(ctx, body)
		if err != nil {
			return nil, SearchRecipesOut{}, err
		}
		out := SearchRecipesOut{TotalMatches: len(ids)}
		if len(ids) > limit {
			ids = ids[:limit]
		}
		for _, r := range c.RecipesConcurrent(ctx, ids) {
			if r != nil {
				out.Recipes = append(out.Recipes, summarize(r))
			}
		}
		return nil, out, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_search_filters",
		Description: "List the search filter facets available on Valdemarsro: meal, season, duration, theme, allergens and special diets, with their ids (usable in search_recipes as term_ids).",
	}, func(ctx context.Context, req *mcp.CallToolRequest, _ EmptyIn) (*mcp.CallToolResult, *SearchFilters, error) {
		f, err := c.SearchFilters(ctx)
		return nil, f, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_similar_recipes",
		Description: "Get recipes that are similar to / go well with a given recipe ('also try' from Valdemarsro).",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in RecipeIDIn) (*mcp.CallToolResult, SimilarRecipesOut, error) {
		ids, err := c.AlsoTry(ctx, in.RecipeID)
		if err != nil {
			return nil, SimilarRecipesOut{}, err
		}
		out := SimilarRecipesOut{RecipeIDs: ids}
		resolve := ids
		if len(resolve) > toolLimit {
			resolve = resolve[:toolLimit]
		}
		for _, r := range c.RecipesConcurrent(ctx, resolve) {
			if r != nil {
				out.Recipes = append(out.Recipes, summarize(r))
			}
		}
		return nil, out, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_frontpage",
		Description: "Get the current Valdemarsro frontpage as modules (new recipes, seasonal themes, categories, campaign banners).",
	}, func(ctx context.Context, req *mcp.CallToolRequest, _ EmptyIn) (*mcp.CallToolResult, FrontpageOut, error) {
		modules, err := c.Frontpage(ctx)
		if err != nil {
			return nil, FrontpageOut{}, err
		}
		return nil, FrontpageOut{Modules: summarizeModules(modules)}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_mealplan_catalog",
		Description: "List the pre-made weekly meal plans (madplaner) published by Valdemarsro.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, _ EmptyIn) (*mcp.CallToolResult, MealplansOut, error) {
		mps, err := c.Mealplans(ctx)
		return nil, MealplansOut{MealPlans: mps}, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_ingredients",
		Description: "Browse the Valdemarsro ingredient index (råvarer) with names and unit conversions (e.g. 1 spsk flour = 10 g). Ingredient ids can be used to filter search_recipes.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in PageIn) (*mcp.CallToolResult, IngredientsOut, error) {
		page := 1
		if in.Page != nil && *in.Page > 0 {
			page = *in.Page
		}
		ings, p, err := c.IngredientPage(ctx, page)
		if err != nil {
			return nil, IngredientsOut{}, err
		}
		out := IngredientsOut{Ingredients: ings, Page: page}
		if p != nil {
			out.MaxPages = p.MaxPages
		}
		return nil, out, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_info",
		Description: "Get one of the static Valdemarsro info pages: 'about' (the blog), 'goodtoknow' (good to know) or 'terms' (terms & privacy).",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in GetInfoIn) (*mcp.CallToolResult, *InfoOut, error) {
		switch in.Section {
		case "about", "goodtoknow", "terms":
		default:
			return nil, nil, fmt.Errorf("section must be one of: about, goodtoknow, terms")
		}
		d, err := c.Info(ctx, in.Section)
		if err != nil {
			return nil, nil, err
		}
		return nil, &InfoOut{
			Title:   d.Title,
			Text:    strings.Join(htmlToText(d.Content), "\n\n"),
			Image:   d.Image,
		}, nil
	})
}

type FrontpageModuleOut struct {
	Title    string                     `json:"title"`
	ItemType string                     `json:"item_type"`
	Layout   string                     `json:"layout,omitempty"`
	Items    []FrontpageItemOut         `json:"items"`
}

type FrontpageItemOut struct {
	Title string `json:"title,omitempty"`
	ID    *int   `json:"id,omitempty"` // recipe id when applicable
	URL   string `json:"url,omitempty"`
	Media string `json:"media,omitempty"`
}

// summarizeModules flattens frontpage modules into compact items; recipes are
// decoded and linked, other item types fall back to their raw media/name.
func summarizeModules(modules []FrontpageModule) []FrontpageModuleOut {
	out := make([]FrontpageModuleOut, 0, len(modules))
	for _, m := range modules {
		mo := FrontpageModuleOut{Title: m.Title, ItemType: m.ItemType, Layout: m.LayoutType, Items: []FrontpageItemOut{}}
		for _, it := range m.Items {
			item := FrontpageItemOut{}
			var r Recipe
			if err := json.Unmarshal(it.Item, &r); err == nil && r.Title != "" {
				item.Title = r.Title
				item.ID = &r.RecipeID
				item.URL = r.URL
				item.Media = r.Media
			} else {
				// Category / Media / Ingredient items: extract name-ish fields generically.
				var g struct {
					Name  string `json:"name"`
					Title string `json:"title"`
					Media string `json:"media"`
				}
				if err := json.Unmarshal(it.Item, &g); err == nil {
					item.Title = g.Name
					if item.Title == "" {
						item.Title = g.Title
					}
					if item.Media == "" {
						item.Media = g.Media
					}
				}
				if it.CustomName != nil && item.Title == "" {
					item.Title = *it.CustomName
				}
			}
			mo.Items = append(mo.Items, item)
		}
		// Skip banner-only media modules to keep output compact.
		if mo.ItemType == "Media" {
			continue
		}
		out = append(out, mo)
	}
	return out
}

func ptrStr(t *string) string {
	if t == nil {
		return ""
	}
	return *t
}
