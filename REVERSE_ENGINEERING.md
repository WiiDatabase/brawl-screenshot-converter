# Super Smash Bros. Brawl – Screenshot `.bin` Format

**NOTE:** Reverse-engineered and written by Claude Sonnet 4.6.

Reverse-engineered from the proprietary `.bin` files that SSBB saves to SD card.
Analysed from three sample files (2× 16:9, 1× 4:3) by disassembling
`bindecrypt.exe` and `out2jpg.exe` from the original `bin2jpg` tool (2008, [download here](https://wiidatabase.de/downloads/pc-tools/bin2jpg/)).

---

## File Structure

```
[.bin file]
  └─► AES-128-CBC decryption
        └─► [decrypted data]
              ├── [0x00–0x0F]  16-byte header
              ├── [0x10]       format flag (sep byte)
              └── [0x11–...]   payload
```

---

## Layer 1: AES-128-CBC Encryption

The entire `.bin` file is encrypted with AES-128-CBC.

| Parameter | Value |
|-----------|-------|
| Algorithm | AES-128-CBC |
| Key (hardcoded) | `AB01B9D8E1622B08AFBAD84DBFC2A55D` ([SD Key](https://hackmii.com/2008/04/keys-keys-keys/)) |
| IV | First 16 bytes of the `.bin` file |
| Payload | Bytes 16 through end of file |

The key was extracted by disassembling `bindecrypt.exe` — it is written as 16
individual byte constants into a stack buffer and passed directly to the AES
initialisation function.

```sh
openssl enc -d -aes-128-cbc \
  -K AB01B9D8E1622B08AFBAD84DBFC2A55D \
  -iv $(xxd -l 16 -p file.bin) \
  -nopad -in <(tail -c +17 file.bin) \
  -out file.out
```

---

## Layer 2: Decrypted Data

### Header (bytes 0–19)

| Offset | Length | Description |
|--------|--------|-------------|
| `0x00` | 4 | Checksum / hash (varies per file) |
| `0x04` | 4 | Always `21 01 00 DB` (format version?) |
| `0x08` | 4 | Uncompressed data size |
| `0x0C` | 4 | Actual payload size |
| `0x10` | 1 | **Format flag** (sep byte) |
| `0x11` | 3 | Format-specific metadata |

#### Widescreen Detection

The widescreen flag sits **8 bytes before the JPEG data start** in both the raw and
LZSS paths:

| Path | JPEG starts at | Flag at |
|------|---------------|--------|
| Raw (sep `0x00`) | `decrypted[76]` | `decrypted[68]` |
| LZSS (sep ≠ `0x00`) | `decompressed[60]` | `decompressed[52]` |

If the flag byte is non-zero the screenshot was taken in 16:9 mode; zero means 4:3.
This applies to both raw and LZSS files.

### Format Flag (byte 0x10)

| Value | Format | JPEG offset |
|-------|--------|-------------|
| `0x00` | Raw JPEG | Byte 76 of the decrypted data |
| `!= 0x00` (e.g. `0x11`) | LZSS-compressed | Byte 60 of the LZSS output buffer |

---

## Layer 3 (LZSS path): LZSS Decompression

Only applies when the format flag is not `0x00`.

### Input

Compressed data starts at byte **20** of the decrypted data:
(16 header + 1 sep byte + 3 bytes discarded by `out2jpg`)

### Algorithm

Classic LZSS with an 8-bit control byte and a 4096-byte sliding window:

```
For each control byte (1 byte, bits read MSB first):
  For each bit (bit 7 → bit 0):
    0 → literal: copy next byte directly to output
    1 → back-reference:
          B1 = read next byte
          B2 = read next byte

          If (B1 & 0xF0) != 0:   [2-byte token]
            length   = (B1 >> 4) + 1                         [2–16]
            distance = (((B1 & 0x0F) << 8) | B2) + 1        [1–4096]

          Else:                   [3-byte token, long matches]
            B3 = read next byte
            length   = 0x11 + ((B1 & 0x0F) << 4) + (B2 >> 4)   [17–272]
            distance = (((B2 & 0x0F) << 8) | B3) + 1            [1–4096]

          Copy `length` bytes from (output_end - distance)
```

> ⚠️ **Implementation note:** In the 3-byte token length formula, use `+` not `|`
> to combine the nibbles. Although the nibbles occupy different bit positions
> (making `|` and `+` usually equivalent), the addition of `0x11` (= 17, which has
> bit 0 set) can then produce wrong results when `|`-ing the high nibble of B2.
> This causes subtle off-by-one errors in copy lengths that corrupt the output.

### Output Offset

The JPEG stream starts at byte **60** (`0x3C`) of the LZSS output buffer.
The first 60 bytes are an internal header (typically zero-padded with some metadata).

---

## Layer 3 (raw path): Raw JPEG Extraction

When format flag = `0x00`: the JPEG starts at byte **76** of the decrypted data.

```
76 = 16 (header) + 1 (sep byte = 0x00) + 59 (skipped by out2jpg)
```

---

## Aspect Ratio (Wii 16:9)

The Wii always outputs **640 × 480 pixels** regardless of the screen format setting.
In 16:9 mode the pixels are non-square (wider). To display a 16:9 screenshot
correctly it must be stretched horizontally:

```
640 × (16/9) / (4/3) = 640 × 4/3 ≈ 854 pixels wide
Output resolution: 854 × 480
```

---

## Summary: Full Decode Pipeline

```
file.bin
  │
  ├─ IV = file.bin[0:16]
  ├─ AES-128-CBC-Decrypt(key=AB01B9D8E1622B08AFBAD84DBFC2A55D, iv=IV)
  │    → decrypted[0..N]
  │
  ├─ Widescreen? → decrypted[8:12] != decrypted[12:16]
  │
  ├─ if decrypted[16] == 0x00:
  │     jpeg = decrypted[76:]
  │
  └─ else:
        lzss_output = LZSS_Decompress(decrypted[20:])
        jpeg = lzss_output[60:]
        if widescreen: jpeg = stretch_to_854x480(jpeg)
```

---

## Analysed Tools

| File | Role |
|------|------|
| `bindecrypt.exe` | AES-CBC decryption of the `.bin` file |
| `out2jpg.exe` | Header stripping + LZSS decompression → JPEG |
| `cygwin1.dll` | Cygwin runtime (both EXEs are Cygwin binaries) |

Both `.exe` files are stripped PE32 binaries (x86, Windows), compiled around 2008.
Disassembly was done with `objdump`.

### Notable Addresses in `bindecrypt.exe`

| Address | Description |
|---------|-------------|
| `0x401500` | `main()` — assembles the 16-byte AES key on the stack |
| `0x401310` | Main decryption loop (AES-CBC, block by block) |
| `0x401050` | Key-stream generator (LCG, used internally) |
| `0x4081FF` | AES key schedule (`key_size=0x10` → AES-128) |
| `0x4055B7` | AES-128 key expansion |
| `0x402AB7` | AES-ECB single-block decryption (16 bytes) |

### Notable Addresses in `out2jpg.exe`

| Address | Description |
|---------|-------------|
| `0x4012A0` | `main()` — opens files, reads/skips header bytes |
| `0x401050` | LZSS decompressor (dynamically allocated output buffer) |
| `0x401100` | Inner decompression loop (control byte + token processing) |
