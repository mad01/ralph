## 2026-11-13 present: the split slide layout

Change: thismoon #494. A deck section may set `layout: "split"`: the heading and up to 15 words in a left column, exactly one chart, diagram, graph, image, or terminal in a right one. An older present refuses a deck Doc that uses it (`unknown layout "split"`). A share push carries the rendered deck, so an older shared instance takes the page but draws each split slide as a default one, the visual under the text. With the render level in place (#486), the share warns that the instance is older than the page.

Run: on the fleet, nothing; `ralph up` rebuilds the local present. Roll the shared instance to this present or newer before you share a deck that uses `split` to it.

Verify: `/version` on the local present and on the shared instance both report this release or newer. Then open a shared split slide: the visual sits beside the text.

## 2026-11-13 every Go component: rebuild on Go 1.27.4

Change: thismoon #489. Go 1.27.4 fixes GO-2026-6859, an HTTP/1 server crash in `net/http` that most services reach, and `go.mod` now requires it. A machine with an older Go downloads the 1.27.4 toolchain for the build, so this change and the consuming repo's Go pin can land in either order. A plain `ralph up` rebuilds only the components whose own directory changed, so most binaries would keep the old Go.

Run, in order:

1. After the consuming repo's Go pin moves to 1.27.4, `ralph up`, so code outside this repo builds on it too.
2. `ralph up --reset-builds`, so every component rebuilds.
3. Start new Claude Code sessions: a running session keeps its MCP servers on the old binaries.

Verify: `go version -m ~/code/bin/csl | head -1` prints `go1.27.4`, and so does any other thismoon binary. `zsh -lic 'go version'` run from the home directory prints `go1.27.4`.
