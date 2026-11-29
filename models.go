package main

// JSON models mirroring the shapes returned by https://www.valdemarsro.dk/api/v2/.
// Field names match the wire format exactly (snake_case where the API uses it).

import (
	"encoding/json"
	"strconv"
)

// FlexVal accepts JSON numbers or strings ("16" / 16) — the API is inconsistent.
type FlexVal json.RawMessage

func (f *FlexVal) UnmarshalJSON(b []byte) error {
	*f = append((*f)[:0], b...)
	return nil
}

func (f FlexVal) String() string {
	if len(f) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(f, &s); err == nil {
		return s
	}
	var n float64
	if err := json.Unmarshal(f, &n); err == nil {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	return string(f)
}

func (f FlexVal) MarshalJSON() ([]byte, error) {
	if len(f) == 0 {
		return []byte(`null`), nil
	}
	return f, nil
}

type Category struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Alias string `json:"alias"`
}

type IngredientRef struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Plural   string `json:"plural"`
	Type     string `json:"type"`
	Alias    string `json:"alias"`
	TagAlias []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"tag_alias"`
	Allergens []string `json:"allergens"`
}

type RecipeIngredient struct {
	Amount         *float64       `json:"maengde"`
	Unit           string         `json:"enhed"`
	UnitPlural     string         `json:"enhed_plural"`
	ConvertedValue *float64       `json:"converted_amount"`
	ConvertedUnit  string         `json:"converted_type"`
	Text           string         `json:"tekst"`
	IsHeading      bool           `json:"overskrift"`
	Ingredient     *IngredientRef `json:"ingrediens"`
}

type ServingAmount struct {
	Antal FlexVal `json:"antal"` // string or number on the wire
	Unit  string  `json:"maengde"`
	Note  string  `json:"note"`
}

type TimeFields struct {
	WorkTime string `json:"arbejdstid"`
	Total    string `json:"i_alt"`
}

type RecipeFields struct {
	Servings  *ServingAmount `json:"personer_maengde"`
	Time      *TimeFields    `json:"tid"`
	ShelfLife string         `json:"holdbarhed"`
	Storage   string         `json:"opbevaring"`
	Freezable bool           `json:"kan_fryses"`
}

type Nutrients struct {
	KJ      float64 `json:"kj"`
	Kcal    float64 `json:"kcal"`
	Fat     float64 `json:"fat"`
	Carbs   float64 `json:"carbs"`
	Protein float64 `json:"protein"`
}

type Nutrition struct {
	Total      *Nutrients `json:"total"`
	PerServing *Nutrients `json:"per_serving"`
	Per100g    *Nutrients `json:"per_100g"`
	Weight     float64    `json:"weight"`
}

type Related struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
}

// Recipe is the full recipe object as returned by recipes/page/{n} and recipes/{id}.
type Recipe struct {
	ID          int                `json:"id"`
	RecipeID    int                `json:"recipe_id"`
	CreatedAt   string             `json:"created_at"`
	UpdatedAt   string             `json:"updated_at"`
	Priority    int                `json:"priority"`
	Premium     bool               `json:"premium"`
	Categories  []Category         `json:"categories"`
	Title       string             `json:"title"`
	Media       string             `json:"media"`
	Description string             `json:"description"`
	Directions  string             `json:"directions"`
	Ingredients []RecipeIngredient `json:"ingredients"`
	Related     []Related          `json:"related"`
	Suggestions []int              `json:"suggestions"`
	Fields      *RecipeFields      `json:"fields"`
	Nutrition   *Nutrition         `json:"nutrition"`
	URL         string             `json:"url"`
	PrintURL    string             `json:"print_url"`
}

type Pagination struct {
	Total    int `json:"total"`
	Page     int `json:"page"`
	MaxPages int `json:"max_pages"`
	PerPage  int `json:"per_page"`
	Urls     struct {
		Previous *string `json:"previous"`
		Next     *string `json:"next"`
	} `json:"urls"`
}

type recipePageResponse struct {
	Data       []Recipe    `json:"data"`
	Pagination *Pagination `json:"pagination"`
	FromCache  bool        `json:"from_cache"`
}

type singleRecipeResponse struct {
	Data *Recipe `json:"data"`
}

type alsoTryResponse struct {
	Data []int `json:"data"`
}

// Search

type SearchRequestBody struct {
	SearchTerm          string `json:"search_term,omitempty"`
	Terms               []any  `json:"terms,omitempty"` // ints (tag/category IDs) or strings ("duration_0")
	Ingredients         []int  `json:"ingredients,omitempty"`
	FavoritesOnly       bool   `json:"favoritesOnly,omitempty"`
	MaxKcalPerPerson    *int   `json:"max_kcal_per_person,omitempty"`
	MinProteinPerPerson *int   `json:"min_protein_per_person,omitempty"`
}

type searchResponse struct {
	Data struct {
		Result []struct {
			PostID   string `json:"post_id"`
			RecipeID int    `json:"recipe_id"`
		} `json:"result"`
	} `json:"data"`
}

type AllergenEntry struct {
	ID   []any `json:"id"` // quirk of the API: paired id/name lists, e.g. [100200, "Gluten"]
	Name []any `json:"name"`
}

type SearchFilters struct {
	Meal      []SearchFilter   `json:"meal"`
	Season    []SearchFilter   `json:"season"`
	Duration  []DurationFilter `json:"duration"`
	Theme     []SearchFilter   `json:"theme"`
	Special   []SearchFilter   `json:"special"`
	Allergens []AllergenEntry  `json:"allergens"`
}

type SearchFilter struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type DurationFilter struct {
	Min  int    `json:"min"`
	Max  int    `json:"max"`
	Name string `json:"name"`
}

type searchFiltersResponse struct {
	Data SearchFilters `json:"data"`
}

// Frontpage

type FrontpageResponse struct {
	Data struct {
		Modules []FrontpageModule `json:"modules"`
	} `json:"data"`
}

type FrontpageModule struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	CellShape  string `json:"cellShape"`
	CellType   string `json:"cellType"`
	ItemType   string `json:"itemType"`   // Recipe | Category | Media | Ingredient
	LayoutType string `json:"layoutType"` // Carousel | List | InfiniteCarousel ("" for media)
	Items      []struct {
		CustomName *string         `json:"customName"`
		Item       json.RawMessage `json:"item"`
		Media      *string         `json:"media"`
		Link       json.RawMessage `json:"link"`
	} `json:"items"`
}

// Mealplans

type mealplansResponse struct {
	Data []MealPlanDescriptor `json:"data"`
}

type MealPlanDescriptor struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Ingredients

type ingredientsResponse struct {
	Data       []Ingredient `json:"data"`
	Pagination *Pagination  `json:"pagination"`
}

type UnitConversion struct {
	FromAmount string `json:"fra_maengde"`
	FromUnit   string `json:"fra_enhed"`
	ToAmount   string `json:"til_maengde"`
	ToUnit     string `json:"til_enhed"`
}

// Conversions tolerates the API returning `false` instead of an empty list.
type Conversions []UnitConversion

func (c *Conversions) UnmarshalJSON(b []byte) error {
	if string(b) == "false" || string(b) == "null" {
		*c = nil
		return nil
	}
	var list []UnitConversion
	if err := json.Unmarshal(b, &list); err != nil {
		return err
	}
	*c = list
	return nil
}

type Ingredient struct {
	ID                 int         `json:"id"`
	Name               string      `json:"name"`
	Plural             string      `json:"plural"`
	StandardConversion string      `json:"standard_conversion"`
	UnitPlural         string      `json:"enhed_plural"`
	Conversion         Conversions `json:"conversion"`
}

// Info pages

type infoResponse struct {
	Data InfoData `json:"data"`
}

type InfoData struct {
	Title   string `json:"title"`
	Content string `json:"content"`
	Image   string `json:"image"`
}

// Error envelope (wp_die): {"code":"wp_die","message":"...","data":{"status":500}}
type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Status int `json:"status"`
	} `json:"data"`
}
