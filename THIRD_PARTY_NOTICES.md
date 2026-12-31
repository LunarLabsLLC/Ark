# Third-party notices

Ark includes work by others. Section 3 of the [licence](LICENSE) asks that these notices stay with every copy of Ark. A change that adds third-party files or packages adds their notice here in the same change.

## Phosphor Icons

| | |
| --- | --- |
| Work | Phosphor Icons, `@phosphor-icons/core` 2.1.1 |
| Source | <https://github.com/phosphor-icons/core> |
| Used for | The interface icons of Ark, as decided in [`docs/design/icons.md`](docs/design/icons.md) |
| In this repository | 20 SVG files of version 2.1.1 in [`packages/brand/tools/phosphor`](packages/brand/tools/phosphor), with a copy of the licence beside them. They draw the specimen in `packages/brand/proof/preview.png` |
| Licence | MIT |

```text
MIT License

Copyright (c) 2023 Phosphor Icons

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## Fonts

Both fonts are in [`packages/brand/design/fonts`](packages/brand/design/fonts) as Latin subsets, TTF and WOFF2. The full licence text of each is in the file named below and travels with the font files.

| Font | Copyright | Licence |
| --- | --- | --- |
| Archivo | Copyright 2020 The Archivo Project Authors (<https://github.com/Omnibus-Type/Archivo>) | SIL Open Font License 1.1, [`Archivo-OFL.txt`](packages/brand/design/fonts/Archivo-OFL.txt) |
| Inter | Copyright 2020 The Inter Project Authors (<https://github.com/rsms/inter>) | SIL Open Font License 1.1, [`Inter-OFL.txt`](packages/brand/design/fonts/Inter-OFL.txt) |

JetBrains Mono is named in the design system and is not in the repository yet. The change that adds it adds its line and its `OFL.txt` here.

## Go modules

These modules and the Go standard library are compiled into `ark-server`. The versions are in [`go.mod`](go.mod). This repository has no copy of them: Go downloads them, each with its full licence text.

**The container image has only the licence of Ark so far.** Before an image is published, it also needs this page and the full licence texts of these modules.

| Module | Copyright | Licence |
| --- | --- | --- |
| Go standard library, `golang.org/x/crypto`, `x/oauth2`, `x/sync`, `x/sys`, `x/text`, `x/time` | 2009 The Go Authors | BSD-3-Clause |
| `google.golang.org/protobuf` | 2018 The Go Authors | BSD-3-Clause |
| `github.com/google/uuid` | 2009, 2014 Google Inc. | BSD-3-Clause |
| `github.com/go-webauthn/webauthn` | 2025 github.com/go-webauthn/webauthn authors | BSD-3-Clause |
| `github.com/go-webauthn/x` | 2021-2023 github.com/go-webauthn authors | BSD-3-Clause |
| `github.com/munnerz/goautoneg` | 2011 Open Knowledge Foundation Ltd. | BSD-3-Clause |
| `github.com/jackc/pgx/v5` | 2013-2021 Jack Christensen | MIT |
| `github.com/jackc/puddle/v2` | 2018 Jack Christensen | MIT |
| `github.com/jackc/pgpassfile` | 2019 Jack Christensen | MIT |
| `github.com/jackc/pgservicefile` | 2020 Jack Christensen | MIT |
| `github.com/beorn7/perks` | 2013 Blake Mizerany | MIT |
| `github.com/boombuler/barcode` | 2014 Florian Sundermann | MIT |
| `github.com/cespare/xxhash/v2` | 2016 Caleb Spare | MIT |
| `github.com/fxamacker/cbor/v2` | 2019-present Faye Amacker | MIT |
| `github.com/go-viper/mapstructure/v2` | 2013 Mitchell Hashimoto | MIT |
| `github.com/golang-jwt/jwt/v5` | 2012 Dave Grijalva, 2021 golang-jwt maintainers | MIT |
| `github.com/philhofer/fwd` | 2014-2015 Philip Hofer | MIT |
| `github.com/tinylib/msgp` | 2014 Philip Hofer, portions 2009 The Go Authors | MIT |
| `github.com/x448/float16` | 2019 Montgomery Edwards⁴⁴⁸ and Faye Amacker | MIT |
| `github.com/coreos/go-oidc/v3` | 2014 CoreOS, Inc | Apache-2.0 |
| `github.com/go-jose/go-jose/v4` | The authors of go-jose | Apache-2.0 |
| `github.com/google/go-tpm` | The authors of go-tpm | Apache-2.0 |
| `github.com/pquerna/otp` | 2014 Paul Querna | Apache-2.0 |
| `github.com/prometheus/client_golang`, `client_model` | 2012-2015 The Prometheus Authors | Apache-2.0 |
| `github.com/prometheus/common` | 2015 The Prometheus Authors | Apache-2.0 |
| `github.com/prometheus/procfs` | 2014-2015 The Prometheus Authors | Apache-2.0 |

From the `NOTICE` files of the modules under Apache-2.0:

- `go-oidc` includes software developed at CoreOS, Inc. (<http://www.coreos.com/>).
- `otp` includes software developed by Paul Querna (<http://paul.querna.org/>).
- `client_golang`, `client_model`, `common` and `procfs` include software developed at SoundCloud Ltd. (<http://soundcloud.com/>).
- `client_golang` includes perks, Copyright 2013-2015 Blake Mizerany, Björn Rabenstein, and Go support for Protocol Buffers, Copyright 2010 The Go Authors.

## restic

The Linux archive includes the unmodified [restic 0.20.0 executable](https://github.com/restic/restic/releases/tag/v0.20.0). Its [licence](https://github.com/restic/restic/blob/v0.20.0/LICENSE) follows.

```text
BSD 2-Clause License

Copyright (c) 2014, Alexander Neumann <alexander@bumpern.de>
All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

* Redistributions of source code must retain the above copyright notice, this
  list of conditions and the following disclaimer.

* Redistributions in binary form must reproduce the above copyright notice,
  this list of conditions and the following disclaimer in the documentation
  and/or other materials provided with the distribution.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```
