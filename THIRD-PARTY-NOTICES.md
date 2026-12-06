# Third-party notices

Tartarus is dual-licensed under MIT and Apache-2.0 (`LICENSE-MIT`, `LICENSE-APACHE`).
The following part is derived from third-party code.

## `core/t_json` (derived from jsmn)

`core/t_json/t_json.c` and `t_json.h` are derived from **jsmn**
(https://github.com/zserge/jsmn) by Serge A. Zaitsev, used under the MIT licence
below. The parser state, token layout, type flags, error codes and the shape of the
main parse loop follow jsmn; the code was rewritten for fixed-width types,
freestanding ISO C89 and the Tartarus gates. Anyone redistributing `t_json`, including a
`tartarus export` of it or of a slice that depends on it, must include this notice
(the exporter does not add it automatically yet).

Tier 0 code must be clean-room (Andrew, 2026-12-06): `t_json` is scheduled for a
clean-room reimplementation in v0.4.0, specified from jsmn's behaviour. This notice
is removed when that replacement lands.

```
Copyright (c) 2010 Serge A. Zaitsev

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.

```
