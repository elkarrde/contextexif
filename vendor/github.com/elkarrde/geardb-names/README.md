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

## Lens IDs

Some bodies write a number instead of a lens name: a Minolta/Sony A-mount body's
MakerNote LensType. `LensesByID` gives the records that report it, the default first:

```go
for _, id := range ix.LensesByID(names.MinoltaA, 25961) {
    fmt.Println(id.Lens.Name, id.IsDefault, id.NeedsReview)
}
// Minolta AF 28mm F2 true true
// Minolta AF 28mm F2 RS false true
```

One number can stand for several lenses, so pick as `NAME-INDEX.md` says: the record
in the photographer's own gear, if exactly one of them is there; else the one with
`IsDefault`. `NeedsReview` means the number doesn't tell the lens's generations apart
(original, New, RS, II) and the default is the simplest one: an assumption, so say so.
A catch-all number ("Tamron Lens (255)") has records but no default.

## A photographer's own gear: `myapi`

Package `github.com/elkarrde/geardb-names/myapi` reads a photographer's gear from iso3200.net
with the key they made at `/my/tokens/`: who they are, and the lenses and cameras they have
had. Unlike
`names` it goes on the network, and only when called. Read-only.

```go
c := &myapi.Client{Key: key, UserAgent: "kmd-exif/0.10.0"}
me, err := c.Me(ctx)                              // whose key it is
lenses, err := c.Lenses(ctx, "minolta-sony-a")    // every status; match on Lens (the slug)
cameras, err := c.Cameras(ctx, "")                // every status; match on Camera (the slug)
```

`ErrUnauthorized` means the key was refused: ask for a new one. `SaveKey` / `LoadKey` keep the
key in a file only its owner can read. The format is `MY-API.md` in the iso3200-geardb repo.

## Compatibility

The format is `NAME-INDEX.md` in the iso3200-geardb repo. `Parse` refuses any format
or version it doesn't know. Tests run against fixtures the Python reference generates.

## License

MPL-2.0. See `LICENSE`.
