# Brawl Screenshot Converter

Converts Super Smash Bros. Brawl screenshot `.bin` files (saved to SD card) to JPEG. Also handles widescreen pictures correctly.

Reverse-engineered & coded by Claude.

## Usage

```sh
Usage: brawl-screenshot-converter [-o dir] <file.bin|directory> ...

Converts Super Smash Bros. Brawl screenshot .bin files to JPEG.
Directories are scanned for .bin files.

  -o, --output string   output directory (default: same as input file)
  -V, --version         print version and exit
```

Directories are scanned for `.bin` files.

**Convert a single file:**
```sh
brawl-screenshot-converter al_080229_1940.bin
# → al_080229_1940.jpg  [16:9]
```

**Convert all screenshots on an SD card:**
```sh
brawl-screenshot-converter -o ~/Pictures/brawl /Volumes/SD/private/wii/app/RSBP/st
```

The detected aspect ratio is printed for every file:
```
OK  al_260518_1425.bin      -> /output/al_260518_1425.jpg  [16:9]
OK  al_260518_1426.bin      -> /output/al_260518_1426.jpg  [4:3]
```

## Building

Requires Go 1.21+.

```sh
git clone https://github.com/WiiDatabase/brawl-screenshot-converter
cd brawl-screenshot-converter
go build -o brawl-screenshot-converter .
```

Pre-built binaries for Linux, macOS, and Windows are available on the
[Releases](https://github.com/WiiDatabase/brawl-screenshot-converter/releases) page.

## Web version

The converter also runs entirely in the browser via WebAssembly. Drop `.bin`
files onto the page, preview the results, and download the JPEGs — no files
leave your machine.

Build the static site into `site/`:

```sh
./build-site.sh
```

The sources live in `web/`. The build writes the WebAssembly module and
`wasm_exec.js` to `site/assets/` with a content hash in the file name and
rewrites the references in `index.html`, so every deployment gets fresh URLs.

Then serve the `site/` directory with any static file server:

```sh
python3 -m http.server -d site 8080
```

`web/icon.svg` is the source of the two icon files:

```sh
magick -background none web/icon.svg -trim +repage -resize 48x48 \
    -background none -gravity center -extent 48x48 \
    -define icon:auto-resize=48,32,16 web/favicon.ico
magick -size 512x512 radial-gradient:'#ffffff'-'#cfe0f5' /tmp/bg.png
magick -background none web/icon.svg -trim +repage -resize 392x392 /tmp/cam.png
magick /tmp/bg.png /tmp/cam.png -gravity center -composite PNG24:web/icon.png
```

`og-image.svg` in the repository root is the source of `web/og-image.png`. It
draws the top bar and the banner at 1200x630 and needs the Arial Black font:

```sh
magick og-image.svg -strip PNG24:web/og-image.png
```

## How it works

See [REVERSE_ENGINEERING.md](REVERSE_ENGINEERING.md) for a full writeup of the
`.bin` format, including the AES key, the LZSS algorithm, and how the aspect ratio
is detected.
