# numerology

HTTP API that finds arithmetic expressions equaling a target number from input digits (rework of [nbr23/numerology](https://github.com/nbr23/numerology)). The static frontend in `static/` is embedded into the binary and served at `/`.

## Usage

```bash
go build && ./numerology
# Frontend at http://localhost:8080/
# API at http://localhost:8080/api
```

```bash
curl localhost:8080/api/23/123456
# 1*2*3*4+5-6

curl localhost:8080/api/23/2023
# 0*2+23

curl localhost:8080/api/23
# Uses today's date (DDMMYYYY) as input

curl localhost:8080/api/42/123456
# Find expression equaling 42

curl 'localhost:8080/api?target=23&digits=123456'
# 1*2*3*4+5-6

curl 'localhost:8080/api?target=23'
# Uses today's date (DDMMYYYY) as input

curl 'localhost:8080/api/23/123456?format=json'
# {"input":"123456","target":23,"expression":"1*2*3*4+5-6","result":23}

curl 'localhost:8080/api/23/123456?format=text'
# Using 123456 to reach 23: 1*2*3*4+5-6 = 23

curl 'localhost:8080/api/23?format=text'
# Today is 18/01/2026 and 0+0*1+1+2+2*6+8 = 23

curl 'localhost:8080/api/23?tz=Europe/Paris'
# Uses today's date in Paris
```

## Configuration

| Variable | Default | Description |
|----------|---------|-------------|
| `HOST` | `0.0.0.0` | Bind address |
| `PORT` | `8080` | Listen port |
| `CORS_ALLOWED_ORIGIN` | _(unset)_ | Value for `Access-Control-Allow-Origin`. Set to `*` to allow any origin, or a specific origin (e.g. `https://example.com`). When unset, no CORS headers are emitted. |
| `TZ` | `UTC` | IANA time zone used for today's date when no digits and no `tz` parameter are given. |
| `DISABLE_FRONTEND` | _(unset)_ | When set (any non-empty value), the embedded static frontend is not served and only `/api` is exposed. |

## API

### `GET /api/<target>/<input>?format=<format>&tz=<tz>`
### `GET /api?target=<target>&digits=<input>&format=<format>&tz=<tz>`

Returns an expression that evaluates to the target using the provided digits. Both forms are equivalent — pick whichever is more convenient.

- `target`: The number the expression should equal (required)
- `input` / `digits`: Digits to use (optional, defaults to today's date as DDMMYYYY)
- `tz`: IANA time zone for today's date (optional, defaults to the server's `TZ`); also sets when the cached answer expires
- `format`: Output format (optional, defaults to `raw`)
  - `raw`: Expression only (e.g., `1+2*3+4+5+6`)
  - `json`: JSON object with input, target, expression, result
  - `text`: Human-readable sentence
- Non-digit characters in input are filtered out
- Uses standard operator precedence (`*` `/` before `+` `-`)
- Integer division only (non-divisible operations skipped)
- Returns first valid expression found
- At most 12 digits; the search is capped at 5 seconds
- Returns 404 if no solution exists
- Returns 400 if target is not a valid integer, input has more than 12 digits, or `tz` is not a known time zone
- Returns 503 if the search times out

## Algorithm

1. Generate all permutations of input digits
2. For each permutation, generate all groupings (partitions into multi-digit numbers)
3. For each grouping, try all operator combinations (`+` `-` `*` `/`)
4. Evaluate with standard precedence, return first expression equaling the target
