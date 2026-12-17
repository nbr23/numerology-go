# numerology

HTTP API that finds arithmetic expressions equaling a target number from input digits (rework of [nbr23/numerology](https://github.com/nbr23/numerology)). The static frontend in `static/` is embedded into the binary and served at `/`.

## Usage

```bash
go build && ./numerology
# Frontend at http://localhost:8080/
# API at http://localhost:8080/api
```

Or in Docker, on the same port:

```bash
docker compose up --build
```

```bash
curl localhost:8080/api/23/123456
# 12-35+46

curl localhost:8080/api/23/2023
# 0*2+23

curl localhost:8080/api/23
# Uses today's date (DDMMYYYY) as input

curl localhost:8080/api/42/123456
# Find expression equaling 42

curl 'localhost:8080/api?target=23&digits=123456'
# 12-35+46

curl 'localhost:8080/api?target=23'
# Uses today's date (DDMMYYYY) as input

curl 'localhost:8080/api/23/123456?format=json'
# {"input":"123456","digits":"123456","target":23,"expression":"12-35+46","result":23}

curl 'localhost:8080/api/23/123456?format=text'
# 123456 is 12-35+46, which equals 23

curl 'localhost:8080/api/23?format=text'
# Today is 18/01/2026 and 10-20-28+61 = 23

curl 'localhost:8080/api/23?tz=Europe/Paris'
# Uses today's date in Paris

curl 'localhost:8080/api/23/334?extended=1'
# 3^3-4

curl 'localhost:8080/api/23/334?ops=-^'
# 3^3-4

curl 'localhost:8080/api/91/19?rearrange=0'
# 404: 1 and 9 must stay in that order

curl 'localhost:8080/api/23/maxence?letters=1'
# 15-3-45+56 (M=4 A=1 X=6 E=5 N=5 C=3 E=5)
```

## Configuration

| Variable | Default | Description |
|----------|---------|-------------|
| `HOST` | `0.0.0.0` | Bind address |
| `PORT` | `8080` | Listen port |
| `CORS_ALLOWED_ORIGIN` | _(unset)_ | Value for `Access-Control-Allow-Origin`. Set to `*` to allow any origin, or a specific origin (e.g. `https://example.com`). When unset, no CORS headers are emitted. |
| `TZ` | `UTC` | IANA time zone used for today's date when no digits and no `tz` parameter are given. |
| `DISABLE_FRONTEND` | _(unset)_ | When set (any non-empty value), the embedded static frontend is not served and only `/api` is exposed. |
| `PUBLIC_BASE_URL` | _(unset)_ | Absolute HTTP(S) frontend URL for the canonical link and social previews, including any mount path (e.g. `https://example.com/tools/numerology/`). |

## API

### `GET /api/<target>/<input>?format=<format>&tz=<tz>&ops=<ops>&parens=<bool>&rearrange=<bool>&letters=<bool>&extended=<bool>`
### `GET /api?target=<target>&digits=<input>&format=<format>&tz=<tz>&ops=<ops>&parens=<bool>&rearrange=<bool>&letters=<bool>&extended=<bool>`

Returns an expression that evaluates to the target using the provided digits. Both forms are equivalent — pick whichever is more convenient.

- `target`: The number the expression should equal (required)
- `input` / `digits`: Digits to use (optional, defaults to today's date as DDMMYYYY)
- `tz`: IANA time zone for today's date (optional, defaults to the server's `TZ`); also sets when the cached answer expires
- `ops`: Operators the expression may use, any of `+` `-` `*` `/` `^` (optional, defaults to `+-*/`). An unescaped `+` arrives as a space and is read as `+`
- `parens`: Allow parentheses (optional, defaults to `false`). Solves more inputs; the answer is never worse than without it
- `rearrange`: Allow the digits to be reordered (optional, defaults to `true`). When `false`, the digits appear in the expression in input order
- `letters`: Count letters as digits with the Pythagorean table, `A`=1 to `I`=9, `J`=1 to `R`=9, `S`=1 to `Z`=8 (optional, defaults to `false`). Only unaccented `A`–`Z` count
- `extended`: Shorthand for `ops=+-*/^&parens=true` (optional, defaults to `false`); an explicit `ops` or `parens` takes precedence
- `format`: Output format (optional, defaults to `raw`)
  - `raw`: Expression only (e.g., `1+2*3+4+5+6`)
  - `json`: JSON object with input, digits (the digits solved for, after letters are counted), target, expression, result
  - `text`: Human-readable sentence
- Non-digit characters in input are filtered out, except letters when `letters` is set
- Uses standard operator precedence (`*` `/` before `+` `-`)
- Integer division only (non-divisible operations skipped)
- `^` is right-associative and binds tighter than `*` `/`; exponents must be non-negative and `0^0` is excluded
- Intermediate values are limited to ±2^40
- Ranks answers by: numbers of at most 2 digits, then fewest operators, then fewest parentheses, then `+` over `-` over `*` over `/` over `^`
- Multi-digit numbers never start with `0`
- At most 12 digits; the search is capped at 5 seconds
- Returns 404 if no solution exists
- Returns 400 if target is not a valid integer, input has more than 12 digits, `tz` is not a known time zone, `ops` holds anything but those five operators, or a boolean parameter is not a boolean
- Returns 503 if the search times out, or if `parens` gives up before finding any answer

## Algorithm

1. Find any expression: walk permutations of the digits (only the input order when `rearrange` is
   off), their groupings into numbers, and every combination of the allowed operators, stopping at
   the first that equals the target
2. Refine it: search again by increasing operator count with numbers capped at 2 digits, raising
   the cap one digit at a time if nothing fits, and keep the best-ranked expression
3. With `parens`, refine once more over expression trees: for each set of numbers, combine
   every pair of disjoint subsets with every operator, which covers every parenthesization; with
   `rearrange` off, only adjacent runs of numbers are combined, left before right
4. Each refinement stops after a fixed amount of work, returning the best expression found so far,
   so the same input always yields the same answer
