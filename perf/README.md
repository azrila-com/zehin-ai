# Loading measurement

Test data and scripts that measure how long the web app needs from a click to the content
on screen. Nothing here is part of the product. Use it before and after a change that
should make a view open faster.

## What it does

- `seed.mjs` fills an empty test database with six invented projects. The first one,
  Atlas, has a Chat of 600 messages and 22 threads (three with 150 to 400 messages, two
  with steps of 150 to 400 tool calls), tasks, memory, instructions, pictures and files.
  The rows are written directly with `psql`, because a real step needs a provider. The
  data is the same on every run (fixed random seed), only its times are counted back from
  the moment of the seed. It contains nothing real.
- `stack.sh` starts PostgreSQL in Docker, builds and starts the server of this repository
  with the built web app, and puts Caddy in front with the command of `deploy/compose.yaml`
  (HTTPS, HTTP/2). The stack answers at `https://localhost:8443`.
- `measure.mjs` drives Chromium (Playwright) through the clicks of a usual visit and
  writes `results/summary.md` and `results/raw.json`.
- `compare.mjs` puts the results of several measurements beside each other.
- `profile.mjs` shows where the browser spends the time of a few clicks.
- `style.mjs` shows how much of the page the browser restyles after a click and while the
  pointer moves, and which rules of the style sheet cause it.
- `hints.mjs` prints which shortcut hints are open in six situations, to check that a
  change of their style rules changed nothing.
- `everything.mjs` counts what one fetch of every resource of every project costs.
- `sizes.sql` prints the sizes of a database that decide the loading time.

## Run it

It needs Docker, Go, pnpm, Node 22 or later, `psql`, and Chromium for Playwright
(`PLAYWRIGHT_BROWSERS_PATH` or `npx playwright install chromium`).

```sh
cd perf && npm install --no-package-lock       # playwright-core; this folder is not in the pnpm workspace
./stack.sh up                                  # build, start, seed
node measure.mjs                               # all parts, round trips 0, 100 and 300 ms, 3 runs
./stack.sh down
```

`measure.mjs` takes:

- `--round-trips 0,100` and `--runs 1`;
- `--only clicks,scaling,live` (the parts, see below);
- `--short`: only the clicks inside a project (threads, tabs, Inbox, back to Chat), about
  one minute per run;
- `--megabits 20`: limits the link in both directions;
- `--target` and `--out`;
- `--append`: adds the runs to the results that `--out` already holds. Use it to measure
  two builds in turns, so that a busy minute of the machine does not hit only one of them.

`stack.sh` reads `PERF_DIR` (binary, data, logs; default `/tmp/zehin-perf`) and
`PERF_MEMORY=1` (the database keeps its files in memory). In an environment without the
Go module proxy it builds with `GOPROXY=direct`.

## The parts of the measurement

- **clicks**: one browser with an empty cache loads the app and makes the clicks in
  `lib/clicks.mjs`: threads from the list and from Chat (first time and again), the tabs,
  Inbox, another project, the settings pages, back to Chat. A second browser makes the
  first visits that the first one cannot show, and loads the app with a warm browser cache.
- **scaling**: every thread and every Chat is opened twice without added delay. The
  second time has the data in the cache, so it shows the time of the rendering alone.
- **live**: Chat and the longest thread are open while the server announces changes, the
  window gets the focus and the connection drops. It counts the requests and bytes that
  follow. It changes the state of one or two threads in the test database; seed again
  (`./stack.sh seed`) before a measurement that must start from the same data.

## How a click is measured

`lib/tracker.js` runs in the page. The time of a click runs from the click event to the
first frame after the content is in the page: for a thread its name in the header and its
last message inside the window, for a tab its first row, for a page its heading (the
specs are in `lib/clicks.mjs`). It also records when the first part of the content was
there (`named`, for a thread its name), the first change of the page, whether "Loading…"
was shown and for how long, the API requests with start and end, the longest chain of
requests that waited for each other, the bytes, and the long tasks of the main thread.

The added round trip comes from `lib/delay.mjs`: a TCP proxy between the browser and
Caddy that holds every chunk for half of the round trip in each direction. It works
below TLS, so the connection setup pays the round trips of a real network. Two limits:

- It does not model the slow start of TCP. A large answer costs less here than on a real
  network.
- Without `--megabits` it still passes at most 256 kB per direction and half round trip
  (about 41 Mbit/s at 100 ms, 14 Mbit/s at 300 ms).

Chromium accepts the certificate of the test stack by its key
(`--ignore-certificate-errors-spki-list`). With certificate errors ignored as a whole it
would store nothing in its disk cache, and pictures would be downloaded again on every visit.

## Noise

The times depend on the machine. On a shared machine other work changes them a lot.

- Before every click the script waits until the processor pressure of the last 10 seconds
  (`/proc/pressure/cpu`, Linux) is below `PERF_QUIET` percent (default 12), for 20 seconds
  at most. Every step records the pressure in `waiting`, and every visit records the time
  of a fixed piece of work in the page in `machine`.
- `summary.md` shows the median of the runs and the fastest run. Compare a change with
  the code of today in the same session, not with numbers from another day.

## Compare two builds of the web app

Build each variant into its own sub-folder and serve them beside each other. The API of
the test server is behind every address. A second address per build compresses the answers.

```sh
pnpm --filter @zehin/web exec vite build --outDir /tmp/zehin-perf/builds/today
# change the code, then
pnpm --filter @zehin/web exec vite build --outDir /tmp/zehin-perf/builds/changed
perf/stack.sh builds /tmp/zehin-perf/builds   # prints the address of each build
for run in 1 2 3; do
  node perf/measure.mjs --only clicks --short --runs 1 --append --target https://localhost:8444 --out perf/results/changed
  node perf/measure.mjs --only clicks --short --runs 1 --append --target https://localhost:8445 --out perf/results/today
done
node perf/compare.mjs --round-trip 100 today=perf/results/today changed=perf/results/changed
```

The addresses follow the names of the sub-folders in alphabetical order, from port 8444.
`compare.mjs` takes `--round-trip`, `--match TEXT` (only the clicks with that text in the
name) and `--field` (default `content`; for example `named`, `loadingFor`, `requests.all`,
`wire.down`).

For `profile.mjs` build without minification and with source maps
(`vite build --minify false --sourcemap --outDir …/profile`) and pass the `assets` folder
of that build as `--maps`. It lists the script time by package and by function. The time
that the browser needs for style and layout shows as `(program)`, or under the function
that forced it, such as `getComputedStyle` or `getBoundingClientRect`. `style.mjs` tells
which elements and which rules are behind that time.

## The cost of fetching everything

`everything.mjs` fetches every resource of every project once, as a page that polls
"everything" at an interval would do, and prints the requests, the bytes as they are sent,
the bytes with gzip and the time. With `--pid` (Linux) it adds the processor time of
those processes, for example of the server.

```sh
node perf/everything.mjs --pid "$(pgrep -f zehin-perf/zehin)"
```

## Compare the seed with real data

`sizes.sql` prints the sizes that decide the loading time (messages and steps per
conversation, bytes of the bodies and of the step logs). Run it on a real database and on
the test database to see whether the seed is close to real use:

```sh
psql "$DATABASE_URL" -f perf/sizes.sql
```

It reads counts and sizes only, no content.
