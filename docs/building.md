# Building Project B

To change the shell or the core you don't need Chromium at all: start with
[No Chromium needed](#no-chromium-needed). The real app takes a Mac, 150 GB and some patience.

## The pieces

    +-----------------------------------------------------------+
    |  Shell                                     shell/         |
    |  draws what the core tells it, sends back what you do     |
    +-----------------------------------------------------------+
                  |  messages (state down, actions up)
    +-----------------------------------------------------------+
    |  Core, in Go                               core/          |
    |  tabs, windows, profiles, history, bookmarks, downloads,  |
    |  site settings, the ad blocker, updates: every decision   |
    +-----------------------------------------------------------+
                  |  one engine interface (core/engine, a plain C ABI)
    +-----------------------------+   +-------------------------+
    |  C++ adapter      engine/   |   |  Mock engine            |
    |  Chromium's content         |   |  core/mockengine        |
    |  layer, unpatched           |   |  for development, tests |
    +-----------------------------+   +-------------------------+

How they fit, with measurements: [first-app.md](first-app.md).

## No Chromium needed

The shell and the Go core run on the mock engine,
with Go 1.26 or newer and Node:

    git clone https://github.com/debkosh/project-b
    cd project-b
    (cd shell && npm install && npm run build)
    (cd core && go run -tags sqlite_fts5 ./cmd/dev -shell ../shell/dist)    # then open http://127.0.0.1:8765

The first start takes a few minutes, with nothing printed for part of it.

The browser tab stands in for the OS window: mock pages, with the real shell and the real
settings page over them, unchanged.

## The real app

You can also hand [requirements.prompt](../requirements.prompt) to a coding agent on the machine
and let it do these steps.

1. The machine: an Apple silicon Mac with the full Xcode app (not only the command line
   tools) and about 150 GB free.

       sudo xcode-select -s /Applications/Xcode.app
       brew install go node python

2. Chromium, about 60 GB, with no patches to the browser itself (`tools/build.sh` puts in
   its fixes to a build tool, `tools/chromium-patches`):

       tools/fetch-chromium.sh

3. Build. The first build is a full Chromium build: about an hour on a 32-core Mac, several
   hours on a laptop. Later builds take under a minute.

       tools/build.sh

The app is `build/pb/project_b`, a copy of what the build made in `chromium/src/out/pb`, which
every checkout on the machine shares and the next build replaces. Run the copy directly.

Android is built in a Linux VM on the same Mac: [android.md](android.md).

How to test what you built: [testing.md](testing.md#running-the-tests).
