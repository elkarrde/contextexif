module codeberg.org/elkarrde/contextexif

go 1.22

require (
	codeberg.org/elkarrde/exifscalpel v0.3.0
	github.com/BurntSushi/toml v0.4.1
)

// Local bridge until exifscalpel v0.3.0 (adds xmp.ReadProperties) is pushed to
// the module proxy; drop this replace once the tag is public.
replace codeberg.org/elkarrde/exifscalpel => ../exifscalpel
