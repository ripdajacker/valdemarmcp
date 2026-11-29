package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Default values extracted from the app (BuildConfig + TokenInterceptor).
const (
	DefaultBaseURL        = "https://www.valdemarsro.dk/api/v2/"
	DefaultUnauthedAPIKey = "f29fe95ed97d41e3806fe7d7e0181a7e"
)

// Client talks to the Valdemarsro API v2. It is safe for concurrent use.
//
// Auth model (from TokenInterceptor.kt): every request carries ?api_key=<token>.
// The token shipped in the app grants read access to all public content.
type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
	cache   *ttlCache

	// maxConcurrent bounds fan-out requests to the API.
	maxConcurrent chan struct{}
}

func NewClient(baseURL, apiKey string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	if apiKey == "" {
		apiKey = DefaultUnauthedAPIKey
	}
	return &Client{
		baseURL:       strings.TrimSuffix(baseURL, "/"),
		apiKey:        apiKey,
		http:          &http.Client{Timeout: 45 * time.Second},
		cache:         newTTLCache(),
		maxConcurrent: make(chan struct{}, 6),
	}
}

// APIError describes a non-2xx response using the wp_die envelope.
type APIError struct {
	HTTPStatus int
	Code       string
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("valdemarsro api: %s (http %d, code %s)", e.Message, e.HTTPStatus, e.Code)
}

// acquire releases a concurrency slot when the request finishes.
func (c *Client) acquire(ctx context.Context) (func(), error) {
	select {
	case c.maxConcurrent <- struct{}{}:
		return func() { <-c.maxConcurrent }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, out any) error {
	rel := strings.TrimPrefix(path, "/")
	u := c.baseURL + "/" + rel
	if query == nil {
		query = url.Values{}
	}
	query.Set("api_key", c.apiKey)
	u += "?" + query.Encode()

	req, err := http.NewRequestWithContext(ctx, method, u, nil)
	if err != nil {
		return err
	}
	// Without this the API answers errors as HTML pages instead of JSON.
	req.Header.Set("Accept", "application/json")

	release, err := c.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20)) // frontpage is ~5MB
	if err != nil {
		return err
	}

	if resp.StatusCode >= 400 {
		var env apiError
		if json.Unmarshal(body, &env) == nil && env.Message != "" {
			return &APIError{HTTPStatus: resp.StatusCode, Code: env.Code, Message: env.Message}
		}
		return &APIError{HTTPStatus: resp.StatusCode, Code: "http_error", Message: fmt.Sprintf("unexpected status %d", resp.StatusCode)}
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("valdemarsro api: decoding %s: %w", rel, err)
	}
	return nil
}

// cached wraps do() with the TTL cache.
func (c *Client) cached(ctx context.Context, key string, ttl time.Duration, out any, fetch func() error) error {
	if v, ok := c.cache.get(key); ok {
		b, err := json.Marshal(v)
		if err == nil && json.Unmarshal(b, out) == nil {
			return nil
		}
	}
	if err := fetch(); err != nil {
		return err
	}
	c.cache.set(key, out, ttl)
	return nil
}

// RecipePage fetches one page (100 recipes) of the catalog.
// fromdate (YYYY-MM-DD) restricts to recipes updated since then; "" means all.
func (c *Client) RecipePage(ctx context.Context, page int, fromdate string) ([]Recipe, *Pagination, error) {
	var resp recipePageResponse
	q := url.Values{}
	if fromdate != "" {
		q.Set("fromdate", fromdate)
	}
	q.Set("r", "1")
	err := c.cached(ctx, fmt.Sprintf("recipes/page/%d?%s", page, q.Encode()), 15*time.Minute, &resp, func() error {
		return c.do(ctx, http.MethodGet, fmt.Sprintf("recipes/page/%d", page), q, &resp)
	})
	if err != nil {
		return nil, nil, err
	}
	return resp.Data, resp.Pagination, nil
}

// Recipe fetches a single recipe by its recipe_id.
func (c *Client) Recipe(ctx context.Context, id int) (*Recipe, error) {
	var resp singleRecipeResponse
	err := c.cached(ctx, fmt.Sprintf("recipe/%d", id), 12*time.Hour, &resp, func() error {
		return c.do(ctx, http.MethodGet, fmt.Sprintf("recipes/%d", id), nil, &resp)
	})
	if err != nil {
		return nil, err
	}
	if resp.Data == nil {
		return nil, fmt.Errorf("recipe %d not found", id)
	}
	return resp.Data, nil
}

// AlsoTry returns related recipe IDs for a recipe.
func (c *Client) AlsoTry(ctx context.Context, id int) ([]int, error) {
	var resp alsoTryResponse
	err := c.cached(ctx, fmt.Sprintf("alsotry/%d", id), 6*time.Hour, &resp, func() error {
		return c.do(ctx, http.MethodGet, fmt.Sprintf("recipes/%d/alsotry", id), nil, &resp)
	})
	if err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// Search runs a catalog search and returns matching recipe IDs.
func (c *Client) Search(ctx context.Context, body SearchRequestBody) ([]int, error) {
	key := "search/" + mustJSON(body)
	var resp searchResponse
	err := c.cached(ctx, key, 15*time.Minute, &resp, func() error {
		payload, err := json.Marshal(body)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/search?api_key="+url.QueryEscape(c.apiKey), strings.NewReader(string(payload)))
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Content-Type", "application/json")

		release, err := c.acquire(ctx)
		if err != nil {
			return err
		}
		defer release()

		httpResp, err := c.http.Do(req)
		if err != nil {
			return err
		}
		defer httpResp.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(httpResp.Body, 8<<20))
		if err != nil {
			return err
		}
		if httpResp.StatusCode >= 400 {
			var env apiError
			if json.Unmarshal(raw, &env) == nil && env.Message != "" {
				return &APIError{HTTPStatus: httpResp.StatusCode, Code: env.Code, Message: env.Message}
			}
			return &APIError{HTTPStatus: httpResp.StatusCode, Code: "http_error", Message: fmt.Sprintf("unexpected status %d", httpResp.StatusCode)}
		}
		return json.Unmarshal(raw, &resp)
	})
	if err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(resp.Data.Result))
	for _, r := range resp.Data.Result {
		ids = append(ids, r.RecipeID)
	}
	return ids, nil
}

// SearchFilters returns the filter facets (meal, season, duration, theme, allergens, special).
func (c *Client) SearchFilters(ctx context.Context) (*SearchFilters, error) {
	var resp searchFiltersResponse
	err := c.cached(ctx, "search/filters", 6*time.Hour, &resp, func() error {
		return c.do(ctx, http.MethodGet, "search/filters", nil, &resp)
	})
	if err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// Frontpage returns the frontpage modules.
func (c *Client) Frontpage(ctx context.Context) ([]FrontpageModule, error) {
	var resp FrontpageResponse
	err := c.cached(ctx, "frontpage", 30*time.Minute, &resp, func() error {
		return c.do(ctx, http.MethodGet, "frontpage", nil, &resp)
	})
	if err != nil {
		return nil, err
	}
	return resp.Data.Modules, nil
}

// Mealplans lists the pre-made meal plans in the catalog.
func (c *Client) Mealplans(ctx context.Context) ([]MealPlanDescriptor, error) {
	var resp mealplansResponse
	err := c.cached(ctx, "mealplans", 6*time.Hour, &resp, func() error {
		return c.do(ctx, http.MethodGet, "mealplans", nil, &resp)
	})
	if err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// IngredientPage fetches one page of the ingredient index (with unit conversions).
func (c *Client) IngredientPage(ctx context.Context, page int) ([]Ingredient, *Pagination, error) {
	var resp ingredientsResponse
	err := c.cached(ctx, fmt.Sprintf("ingredients/page/%d", page), 24*time.Hour, &resp, func() error {
		return c.do(ctx, http.MethodGet, fmt.Sprintf("ingredients/page/%d", page), nil, &resp)
	})
	if err != nil {
		return nil, nil, err
	}
	return resp.Data, resp.Pagination, nil
}

// Info fetches an info page: "about", "goodtoknow" or "terms".
func (c *Client) Info(ctx context.Context, section string) (*InfoData, error) {
	var resp infoResponse
	err := c.cached(ctx, "info/"+section, 24*time.Hour, &resp, func() error {
		return c.do(ctx, http.MethodGet, "info/"+section, nil, &resp)
	})
	if err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// RecipesConcurrent fetches several recipes, bounding concurrency and tolerating
// individual failures. The result preserves input order (failed entries are nil).
func (c *Client) RecipesConcurrent(ctx context.Context, ids []int) []*Recipe {
	out := make([]*Recipe, len(ids))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i, id := range ids {
		wg.Add(1)
		go func(i, id int) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			r, err := c.Recipe(ctx, id)
			if err == nil {
				out[i] = r
			}
		}(i, id)
	}
	wg.Wait()
	return out
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}

// ErrNotFound is returned when a resource does not exist.
var ErrNotFound = errors.New("not found")
