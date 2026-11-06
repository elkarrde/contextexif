# geardb-names

Resolves a photographic product name, however a source spells it, onto a record of
the [iso3200.net](https://app.iso3200.net/) catalogue, with no network. It gives the
same answer as the server's `/v1/resolve/`.

```go
data, _ := os.ReadFile("name-index.json.gz")   // or go:embed, or /v1/reference/
ix, err := names.Parse(data)

res, _ := ix.Resolve(names.Lens, "Asahi Super-Takumar 1:1.4/50mm", nil)
if res.Resolved() {
    fmt.Println(res.Match.Name, res.Status)
}
```

## Getting an index

The library holds no data. Your program embeds an index or fetches one:

| From | What |
|---|---|
| `GET https://api.iso3200.net/v1/name-index/` | the index; `ETag` is its fingerprint, `If-None-Match` gives a `304` |
| `GET https://api.iso3200.net/v1/reference/` | the whole catalogue; the index is its `name_index` member |
| `manage.py export_name_index -o name-index.json.gz` | a file to `go:embed` (iso3200-geardb repo) |

`Parse` takes plain JSON or gzip. A parse takes about 70 ms, so do it once.

## Reading an answer

| `Status` | Meaning | What to do |
|---|---|---|
| `exact`, `alias`, `normalised`, `brand` | One record, in `Match`. The status says which tier found it. | Use it. |
| `ambiguous` | Several records could carry this name, ranked in `Candidates`. | Ask a person, or pass a hint. |
| `unknown` | No record. `Candidates` holds close spellings. | Keep the text as written. Offer them, **never apply one automatically**. |

Nothing here is fuzzy, because a wrong film stock on a photograph is worse than none:
`Kodak Portra 4000` suggests Portra 400, 800 and 160, and matches none of them.

**Lenses are often sold in several mounts**, so a lens name alone is often ambiguous.
A hint picks the one that mounts natively:

```go
camera, _ := ix.Resolve(names.Camera, "Canon EOS R5 Mark II", nil)
lens, _ := ix.Resolve(names.Lens, "Brightin Star 16mm F2.8", names.CameraHint(camera.Match))
```

**Save `Slug`, not `ID`.** Ids are internal to one index. `ix.Record(kind, slug)` reads
a saved choice back.

## Compatibility

The format is `NAME-INDEX.md` in the iso3200-geardb repo. `Parse` refuses any format
or version it doesn't know. Tests run against fixtures the Python reference generates.

## License

MPL-2.0. See `LICENSE`.
