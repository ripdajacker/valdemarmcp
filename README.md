# valdemarmcp

A read-only [Model Context Protocol](https://modelcontextprotocol.io) server for
[valdemarsro.dk](https://www.valdemarsro.dk/) — the Danish food blog by
Ann-Christine Hellerup Brandt, with ~1,800 recipes, a searchable catalog,
pre-made meal plans and a full ingredient index.

Written in Go on the [official MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk).
No account or API key of your own is required.

```
┌──────────────┐  stdio   ┌──────────────┐  HTTPS   ┌────────────────────────────┐
│ MCP client   │ ───────► │ valdemarmcp  │ ───────► │ www.valdemarsro.dk/api/v2  │
│ (OpenCode …) │ ◄─────── │ (this repo)  │ ◄─────── │ (custom JSON API)          │
└──────────────┘          └──────────────┘          └────────────────────────────┘
```

## How it works

The site is WordPress, but the public WP REST API is disabled. The official
Valdemarsro Android app talks to a custom JSON API at
`https://www.valdemarsro.dk/api/v2/`, authenticating with an `api_key` query
parameter on every request. The app ships a built-in read-only token that
unlocks all public content — this server uses that token, so it works out of
the box with no credentials.

The API was mapped by decompiling the app (`Valdemarsro_3.4.0_APKPure.xapk`)
with jadx and verifying every endpoint against the live site. The full
reference — including the Premium-only user endpoints not used here — is in
[NOTES.md](NOTES.md).

## Tools

| Tool | Input | Output |
|---|---|---|
| `list_recipes` | `page` (default 1), `fromdate` (YYYY-MM-DD, optional) | Recipe summaries, newest first, 100/page + pagination |
| `get_recipe` | `recipe_id` | Full recipe: plain-text steps, ingredient lines, servings, work/total time, nutrition per serving, URLs |
| `search_recipes` | `search_term`, `term_ids` (filter tags or `"duration_0"` strings), `ingredient_ids`, `max_kcal_per_person`, `min_protein_per_person`, `limit` (default 12, max 25) | Match count + recipe summaries |
| `get_search_filters` | — | Facets with ids: `meal`, `season`, `duration`, `theme`, `allergens`, `special` |
| `get_similar_recipes` | `recipe_id` | "Also try" recipe ids + summaries |
| `get_frontpage` | — | Frontpage modules (new recipes, seasonal themes, categories) |
| `get_mealplan_catalog` | — | Pre-made weekly meal plans (madplaner) |
| `list_ingredients` | `page` | Ingredient index (råvarer) with unit conversions, 100/page |
| `get_info` | `section`: `about` \| `goodtoknow` \| `terms` | Static page title + plain text |

Typical flow: `get_search_filters` or `list_ingredients` for valid ids →
`search_recipes` / `list_recipes` for candidates → `get_recipe` for the full
recipe.

All recipe content is in Danish.

## Quick start

Requires Go 1.25+ (only for building — the binary is self-contained).

```sh
go build -o valdemarmcp .
./valdemarmcp        # speaks MCP over stdio
```

### OpenCode

```sh
opencode mcp add valdemarsro --global -- /path/to/valdemarmcp
opencode mcp list    # should show: ✓ valdemarsro  connected
```

`--global` makes it available in every project; omit it for project-local config.

### Other MCP clients (e.g. Claude Desktop)

```json
{
  "mcpServers": {
    "valdemarsro": {
      "command": "/path/to/valdemarmcp"
    }
  }
}
```

### Example

```jsonc
// tools.valdemarsro.get_mealplan_catalog()
{ "mealplans": [
  { "id": 800,  "name": "Nem hverdag - familievenlig" },
  { "id": 3690, "name": "Valdemarsro" },
  { "id": 799,  "name": "Vegetar" }
]}

// tools.valdemarsro.search_recipes({ "search_term": "gulerodskage", "limit": 3 })
{ "total_matches": 1385,
  "recipes": [
    { "id": 27887, "title": "Gulerodskage", "url": "https://www.valdemarsro.dk/gulerodskage_opskrift/" },
    …
]}
```

## Configuration

| Environment variable | Default | Purpose |
|---|---|---|
| `VALDEMARSRO_BASE_URL` | `https://www.valdemarsro.dk/api/v2/` | API base URL |
| `VALDEMARSRO_API_KEY` | the app's public read token | API key override |

Responses are cached in memory to stay polite to the site:

| Data | TTL |
|---|---|
| Single recipes | 12 h |
| Ingredients, info pages | 24 h |
| Filters, meal plans, "also try" | 6 h |
| Catalog pages, search results | 15 min |
| Frontpage | 30 min |

Outbound requests are bounded (max 6 concurrent to the API, 4 within fan-out
resolution) so bulk operations never hammer the site.

## Development

```
main.go     bootstrap: env config, MCP server over stdio
client.go   API client: api_key injection, error mapping, TTL cache, bounded concurrency
models.go   wire models (tolerant of the API's type quirks)
tools.go    the 9 MCP tools and their schemas
cache.go    minimal TTL cache
```

```sh
go test          # integration tests — call the live API end-to-end
go test -short   # skip network tests
```

The tests connect through the SDK's in-memory transport, call every tool, and
assert against real responses (e.g. the full catalog and search round-trips).

## Scope and disclaimer

Deliberately read-only: the app's user features — personal meal plan, shopping
list, favorites and notes — need a Valdemarsro Premium account. Those endpoints
are fully documented in [NOTES.md](NOTES.md) if support is ever added.

This is an unofficial integration that uses the site's app API as-is; content
belongs to Valdemarsro. The caching and concurrency limits above are the
politeness policy — keep them in place.
