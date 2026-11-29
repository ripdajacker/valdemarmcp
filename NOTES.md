# Valdemarsro API investigation (from site + app XAPK)

Source artifacts: https://www.valdemarsro.dk/ (WordPress + custom JSON API) and
`Valdemarsro_3.4.0_APKPure.xapk` → base APK `dk.valdemarsro.app.apk`
(app code package `dk.makeable.valdemarsro`, Kotlin/Retrofit/OkHttp/Room,
Firebase for push/analytics, RevenueCat for subscriptions).
Decompiled sources used for evidence: `/tmp/opencode/valdemarsro/jadx_out/sources/`.

## API base & auth

- Base URL (`BuildConfig.BASE_URL`): `https://www.valdemarsro.dk/api/v2/`
  (staging twin `https://staging.valdemarsro.dk/api/v2/` sits behind nginx basic auth).
- **Auth is a query parameter, not a header.** `TokenInterceptor` appends
  `api_key=<token>` to every request URL.
- Tokens:
  - Logged-in users: `api_token` returned by `POST users/login`.
  - Logged out: the app falls back to `BuildConfig.UNAUTHED_API_TOKEN`
    = `f29fe95ed97d41e3806fe7d7e0181a7e`, which grants **full read access to the
    public catalog** (recipes, search, frontpage, ingredients, mealplan catalog,
    info pages). Verified live: all GETs below return 200 with this token.
- Errors: send `Accept: application/json`, otherwise errors come back as an HTML
  WordPress page. Error envelope: `{"code":"wp_die","message":"Unauthorized.","data":{"status":500}}`
  — note the server answers **HTTP 500 (not 401)** for missing/invalid `api_key`.
- Firebase (`valdemarsro-production`, key `AIzaSyDT2yC5uzJIBsqmSM_ytPIQUbZIdqFNYO0`)
  is used for push/analytics only; **not** needed for API auth. RevenueCat public
  key `goog_jKDDEKvGEzyPyVPOaaedPUPLsqK` handles Premium subscription receipts.

## Endpoints (observed from `ValdemarsroAPI.kt`, verified live where noted)

### Read-only (work with the unauthed token)

| Method & path | Purpose / response `data` |
|---|---|
| `GET recipes/page/{page}?fromdate=&r=1` | Paged catalog. 100/page, ~1795 recipes, `pagination{total,page,max_pages,per_page,urls.next}`. `fromdate` = sync filter (`YYYY-MM-DD`, recipes updated since), `r` = cache buster. |
| `GET recipes/{recipeId}` | Single full recipe (title, description, HTML `directions`, `ingredients[]`, `fields{tid{arbejdstid,i_alt},personer_maengde{antal,maengde,note},holdbarhed,opbevaring,kan_fryses}`, `nutrition{total,per_serving,per_100g}`, `categories[]`, `related[]`, `suggestions[]`, `media` (image URL), `url`, `print_url`, `premium`). |
| `GET recipes/{recipeId}/alsotry` | List of related recipe **IDs**. |
| `POST search` | Body `{"search_term": str, "terms": [term...], "ingredients": [id...], "favoritesOnly": bool, "max_kcal_per_person": int, "min_protein_per_person": int}` → `data.result[{post_id,recipe_id}]` (IDs only; resolve via `GET recipes/{id}`). |
| `GET search/filters` | Filter facets: `meal`, `season`, `duration{min,max,name}`, `theme`, `allergens`, `special` each as `{id,name}` lists. |
| `GET frontpage` | Homepage: `data.modules[]` `{id,title,cellType(Medium/Large/...),cellShape,itemType(Recipe/Category/Media/Ingredient),layoutType(Carousel/List/InfiniteCarousel),items[{customName,item}]}` where `item` is a full Recipe / Category / Media object. Large (~5 MB). |
| `GET salespage`, `salespage-favorites`, `salespage-mealplans`, `salespage-recipe`, `salespage-shoppinglist` | Same module format; upsell screens. |
| `GET mealplans` | Catalog of pre-made meal plans: `data[{id,name}]` (e.g. 800 "Nem hverdag - familievenlig"). |
| `GET ingredients/page/{n}` | Ingredient index with unit conversions: `data[{id,name,plural,standard_conversion,enhed_plural,conversion[{fra_maengde,fra_enhed,til_maengde,til_enhed}]}]`. |
| `GET info/about`, `info/goodtoknow`, `info/terms` | `data{title,content(HTML),image}`. |
| `GET print` | URLs for printable PDF of the user's mealplan/shopping list (web premium URLs). |

### User-scoped (require a logged-in `api_key`)

| Method & path | Body → response |
|---|---|
| `POST users/login` | `{email,password}` → `data{api_token,user_id,error}` |
| `POST users/create` | `{name,email,password,newsletter,friend,premium}` → `LoginResponse` |
| `GET users/forgot-password?email=` | → `data`/`error` |
| `GET users/{userid}` | → `data` User `{name,email,friend,newsletter,mealplan_category,premium_web_subscription,product_id,...}` |
| `PUT users/{userid}` | `UpdateUserRequestBody` (partial user fields + purchase fields) |
| `POST users/{userId}/delete?token=` | delete account |
| `GET users/{userid}/favorites` | → `data[{recipe_id,servings}]` |
| `POST users/{userid}/favorites` | `{recipe_id}` toggles favorite |
| `GET users/{userid}/mealplans` | → `data{mealPlanData}` = `FoodPlanData{beforeLastWeek,lastWeek,currentWeek,nextWeek,afterNextWeek,category}`; each `FoodPlanWeek{id,title,weekNumber,weekDays[{day,id,recipeId,customText,main,sides[]}],lunches[],sweets[]}` |
| `POST users/{userid}/mealplans` | (implied) add plan — not in interface; adding happens via `change` |
| `POST users/{userid}/mealplans/{mealplanid}/change` | `{recipe_id,custom_text,id,type}` |
| `POST users/{userid}/mealplans/{mealplanid}/move` | `{from_day,to_day}` |
| `GET users/{userid}/shopping` | → `data{complete,recipes:[{recipe,servings}],custom:[{id,category,locked,text}]}` |
| `POST users/{userid}/shopping/add` / `update` | `{recipe_id,servings}` |
| `POST users/{userid}/shopping/remove` | `{recipe_id}` |
| `GET users/{userid}/shopping/clear` | clears list |
| `POST users/{userid}/shopping/item/add` | `{custom_text,category}` |
| `POST users/{userid}/shopping/item/remove` | `{id}` |
| `POST users/{userid}/shopping/item/toggle` | `{id,custom_id}` mark item done/undone |
| `GET users/{userid}/recipenotes` | → `data[{recipe_id,note_content}]` |
| `POST users/{userid}/recipenotes` | `{recipe_id,note_content}` |

## Notes & unknowns

- Date format in models: `YYYY-MM-DD HH:MM:SS` (server local time, apparently CET).
- No premium-locked recipes exist in the current catalog (all 1,795 have `premium:false`),
  so recipe text is fully readable with the unauthed token today.
- Unverified (needs a real account): login response when credentials are wrong,
  whether `users/{id}/mealplans` requires an active Premium, `type` values for
  mealplan `change`, `delete` token flow.
- WP REST API (`/wp-json/`) is disabled for anonymous users; the `/api/v2/` above
  is the only public data channel.
