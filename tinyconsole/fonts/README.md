# Fonts

`Tiny5Mono.bdf` is **Tiny5 Mono** 3.002 by Stefan Schmidt
(<https://github.com/Gissio/font_Tiny5Mono>), a 6×9-cell monospaced pixel
font. Its copyright line reads:

> Copyright 2026 The Tiny5 Mono Project Authors (https://github.com/Gissio/font_Tiny5Mono)

It is licensed under the SIL Open Font License, Version 1.1: see `OFL.txt`
(the copy shipped with the font; its first line is the upstream template's
unfilled placeholder, and the BDF's copyright line above is the real one).

Both files are kept unchanged as the source. `../tiny5mono_glyphs.go` is
generated from the BDF by `../internal/bdfgen` (`go generate` in
`ntconsole/tinyconsole`); it holds a subset of the glyphs as a bitmap table,
which is a modified version of the font under the same license.
