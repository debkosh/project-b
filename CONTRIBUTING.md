# Contributing to Project B

Thank you for looking. Issues and pull requests are welcome, and small ones are as useful as big
ones. This page has what you need to start.

## Ways to help

- **Report what breaks.** [Open an issue](https://github.com/debkosh/project-b/issues/new/choose)
  with what you did, what happened, and your version (Settings, About). A site that looks or works
  wrong is worth reporting too: give its address.
- **Found a security hole?** Please [report it privately](https://github.com/debkosh/project-b/security/advisories/new),
  not in a public issue.
- **Say what you miss.** Tell us what you were trying to do, more than how it should look.
- **Try it on your setup.** Linux is a beta, and phones and keyboards differ more than we can test.
- **Improve a shell, or write one.** A shell is a folder of web pages held only to its messages
  with the core: [docs/shells.md](docs/shells.md).
- **Fix the docs.** If something here was wrong or hard to follow, that is a bug.

[docs/daily-use.md](docs/daily-use.md) lists the known gaps, and [docs/todo.md](docs/todo.md) what
is decided and not built.

## Run it, without Chromium

The shell and the Go core run on a mock engine, in a browser tab. You need Go 1.26 or newer and
Node 22 or newer:

    git clone https://github.com/debkosh/project-b
    cd project-b
    (cd shell && npm install && npm run build)
    (cd core && go run -tags sqlite_fts5 ./cmd/dev -shell ../shell/dist)

The first start takes a few minutes, with nothing printed for part of it. Then open
http://127.0.0.1:8765. The tab stands in for the window: mock pages, with the real shell and
the real settings over them. After a change in `shell/`, run `npm run build` there and reload;
after one in `core/`, start the last command again.

Only a change to the engine's C++ or Java, or to how the real app behaves, needs the full build:
about 150 GB and an Apple silicon Mac. [docs/building.md](docs/building.md)

## Where things are

| Folder | What it is |
|---|---|
| `shell/` | The shells, settings and our other pages, in Vue and Svelte |
| `core/` | Every decision, in Go: tabs, windows, history, settings, updates |
| `core/engine`, `core/mockengine` | The interface to a renderer, and the mock behind it |
| `engine/` | The adapter to Chromium's content layer, in C++ and Java |
| `oskit/`, `browserdata/` | What the app asks of the system, and reading other browsers' data |
| `docs/` | A page for each feature, with why it is as it is |

For anything a person sees, read [docs/design-system.md](docs/design-system.md) and
[docs/ux-guide.md](docs/ux-guide.md) first.

## Test it

Run what your change touches:

    (cd core && go test -tags sqlite_fts5 ./...)       # the core
    (cd shell && npx playwright install chromium)      # once, the browser the shell's tests use
    node shell/e2e/first-app.cjs                       # the Standard shell, on the mock engine
    node shell/e2e/shell-contract.cjs pbshell          # what every shell must do; name the one you changed

`PB_RESULTS=off tools/test.sh mock` runs everything that needs no Chromium build. It takes a while
and also wants Python, Rust and Android's NDK; a test that lacks something says so. The other
groups are in [docs/testing.md](docs/testing.md#running-the-tests).

## Send a change

1. For something big, or a change in how the app behaves, open an issue first, so nobody's work is
   wasted.
2. Fork, make a branch, and keep it to one thing. A small pull request is easier to read and to
   take.
3. Add or change a test when the behaviour changes, and the feature's page in `docs/` with it.
4. In the pull request, say what changes for a person using the app, why, and which tests you ran.
   No tests run by themselves on pull requests yet. For anything visible, add a picture, in light
   and dark.

A maintainer reads it, may ask for changes, and merges it to `main`. It goes out with a later
release.

By sending a change you agree that it is under the project's [MIT licence](LICENSE).
