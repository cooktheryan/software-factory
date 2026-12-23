# schemas

JSON Schemas from `warpdotdev/open-factory-spec@main`. Run:

```
make fetch-schemas
# or
npm run fetch-schemas
```

Files are `.gitignore`d but required for offline AJV validation. They are also embedded in the Go API via `go:embed` (future).
