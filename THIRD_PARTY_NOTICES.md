# Third-Party Notices & Attributions

**Gleam Studio IDE** itself is licensed under the [MIT License](./LICENSE.txt) (`Copyright (c) 2026 ra-mendaisuki`).

This project has **zero external Go module dependencies** (`go.mod` relies exclusively on the Go Standard Library) and **zero third-party JavaScript/CSS libraries** (all frontend HTML, CSS, JavaScript, and SVG/ICO/PNG icon assets are original and embedded via Go's `embed.FS`).

---

## 1. Go Standard Library & Runtime (Compiled Binary Distribution)

Precompiled binaries of Gleam Studio IDE (such as `gleam-ide.exe`) include compiled code from the **Go Standard Library and Go Runtime**, which is distributed under the 3-Clause BSD License:

```text
Copyright (c) 2009 The Go Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google Inc. nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

---

## 2. Host OS Components & Optional External Toolchains (Not Bundled)

Gleam Studio IDE does **not** bundle or redistribute the following external components; it interacts with them dynamically only when already installed on the user's system:

- **Microsoft Edge WebView2 Runtime**: Dynamically loaded from the host Windows operating system (`EmbeddedBrowserWebView.dll`) to render the native desktop GUI window.
- **Gleam CLI (`gleam`)**, **Erlang/OTP (`erl`)**, **Node.js (`node`)**, **Deno (`deno`)**, **Bun (`bun`)**, and **Git (`git`)**: Optional external developer tools invoked as subprocesses if present in the user's `PATH` or configured in IDE Settings.

---

## 3. Trademarks & Ecosystem Disclaimer

- **Gleam** is an open-source programming language created by Louis Pilfold and the Gleam contributors (licensed under Apache-2.0). **Gleam Studio IDE** is an independent, community-developed IDE and is not an official product of, nor endorsed by, the Gleam core team.
- Package catalog summaries included for offline convenience in `internal/toolchain/catalog.go` describe publicly available packages on [Hex.pm](https://hex.pm/); each Hex package remains subject to its own respective open-source license (typically Apache-2.0 or MIT) when added to a user's project.
- Microsoft, Windows, Visual Studio Code, and Microsoft Edge WebView2 are trademarks of Microsoft Corporation. Node.js is a trademark of the OpenJS Foundation. Erlang is a trademark of Ericsson AB.
