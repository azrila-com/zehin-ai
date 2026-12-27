# Zehin AI

Zehin AI gives a software engineer one conversation for each project. A coordinator delegates the work to threads, and each role runs on the AI provider the engineer chose. It is open source. You run it on your own server and you are its only user.

## Install on a server

The server needs:

- Ubuntu 22.04, 24.04 or 26.04, or Debian 12 or 13, on amd64 or arm64
- [Docker Engine](https://docs.docker.com/engine/install/) with the Compose plugin
- A domain name that points to the server
- Ports 80 and 443 open to the internet

```sh
curl -fsSL https://github.com/azrila-com/zehin-ai/releases/latest/download/install.sh | sudo bash -s -- zehin.example.com
```

The command installs [Sysbox](https://github.com/nestybox/sysbox), starts the stack in `/opt/zehin` and prints a setup link. The link works one time. Open it and set the owner password. A wizard then prepares the server: providers, connectors, notifications and the first project.

Run the same command again to update. Projects, sign-ins and settings stay.

**Settings → Updates** shows when a new version is available. While you use the app, the server asks GitHub for the [latest release](https://docs.github.com/en/rest/releases/releases#get-the-latest-release) at most one time each hour. The request carries no data from the server. Nothing updates without your action.

Sysbox tests Ubuntu 22.04 and 24.04. Ubuntu 26.04 and Debian 12 and 13 are not in its [tested list](https://github.com/nestybox/sysbox/blob/master/docs/distro-compat.md). Sysbox expects them to work because their kernel is newer than 5.12.

The server container uses the Docker socket of the host to start run containers. Treat access to the Zehin AI server as access to the host.

## Install the desktop app

The desktop app runs on macOS. Run this command in Terminal on your Mac, with the address of your server:

```sh
curl -fsSL https://github.com/azrila-com/zehin-ai/releases/latest/download/desktop.sh | bash -s -- zehin.example.com
```

The command puts Zehin AI in the Applications folder, saves the server address and opens the app.

**Settings → Updates** shows when the app is older than the newest version. **Update and restart** downloads the newest version from GitHub, checks its signature and installs it. Nothing updates without your action. A desktop app without this button is too old to update itself. Run the same command again one time.

Apple did not notarize the app. Use the command, because macOS does not open a copy that a browser downloaded until you approve it in **System Settings → Privacy & Security**.

## Repository

| Folder        | Content                                                                                         |
| ------------- | ----------------------------------------------------------------------------------------------- |
| `server/`     | The Go server. It serves the API, the gateway, the Git proxy and the built web app.             |
| `connectors/` | The connector standard and the connectors. [The standard](connectors/README.md)                 |
| `web/`        | The React app.                                                                                  |
| `ui/`         | The component library, built on UI SDK and Tailwind CSS. Only this folder imports UI SDK.       |
| `desktop/`    | The Tauri shell for macOS. It opens the address of your server.                                 |
| `image/`      | The image of thread environments.                                                               |
| `deploy/`     | The server image, the Compose file and the install commands for the server and the desktop app. |

## Develop

You need Go 1.27, pnpm 12, git and Docker. pnpm downloads Node.js 26. The desktop app also needs Rust 1.92.

```sh
docker compose up -d                          # PostgreSQL
docker build -t zehin-environment:dev image   # the image of thread environments
pnpm install
pnpm dev                                      # server on :8080, web app on http://localhost:5173
pnpm setup-link                               # prints the link that sets the owner password
```

`dev.env` holds the settings of the development server. Docker must see the `.data` folder at the same path as the server. Docker Desktop and Colima share your home folder in this way.

| Command                              | What it does                                                                                                                  |
| ------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------- |
| `pnpm check`                         | Runs Biome, the TypeScript check and `go vet`.                                                                                |
| `pnpm test`                          | Runs the tests of the server with the PostgreSQL of `docker compose up -d`. The paragraph below the table says more.          |
| `pnpm gen`                           | Generates the database code from SQL and the API types from the server. Run it after a change to a query or an API operation. |
| `pnpm build`                         | Builds the web app into the server and writes `bin/zehin`.                                                                    |
| `go run -tags sample ./server`       | Starts the server with the sample connector.                                                                                  |
| `pnpm --filter @zehin/desktop dev`   | Starts the desktop app.                                                                                                       |
| `pnpm --filter @zehin/desktop build` | Builds `Zehin AI.app`.                                                                                                        |

A test that needs PostgreSQL runs when `ZEHIN_TEST_DATABASE_URL` is the connection string of a development database. `pnpm test` takes it from `dev.env`. A test without Docker creates its own database on that server and drops it. A test that needs Docker runs when `ZEHIN_TEST_IMAGE` names an image of thread environments. When such a test also needs PostgreSQL, it works in the development database itself and removes its projects at the end. The tests with Docker use the runtime in `ZEHIN_ENV_RUNTIME`, or the default runtime of Docker. They keep their data in a folder below the temporary folder, and Docker must see that folder at the same path.

A release signs the update of the desktop app with the key in the `TAURI_SIGNING_PRIVATE_KEY` secret of the repository. `desktop/src-tauri/tauri.conf.json` holds the public key. A build on your computer does not need the key.

The server reads these environment variables.

| Variable               | Meaning                                                                                              |
| ---------------------- | ---------------------------------------------------------------------------------------------------- |
| `ZEHIN_URL`            | The public address of the server.                                                                    |
| `ZEHIN_DATABASE_URL`   | The PostgreSQL connection string.                                                                    |
| `ZEHIN_DATA`           | The full path of the data folder. Docker must see the folder at the same path.                       |
| `ZEHIN_RUN_IMAGE`      | The image that runs a provider CLI for the coordinator and for a thread without an environment.      |
| `ZEHIN_ENV_IMAGE`      | The image of thread environments.                                                                    |
| `ZEHIN_GATEWAY_URL`    | The address at which containers reach the internal port of the server.                               |
| `ZEHIN_ADDR`           | The public listen address. The default is `:8080`.                                                   |
| `ZEHIN_INTERNAL_ADDR`  | The listen address for containers: gateway, Git proxy and outbound proxy. The default is `:8081`.    |
| `ZEHIN_NETWORK`        | The Docker network of run containers.                                                                |
| `ZEHIN_CLOSED_NETWORK` | The Docker network without outbound access, for environments with Limited or None network access.    |
| `ZEHIN_ENV_RUNTIME`    | The container runtime of thread environments. The default is `sysbox-runc`. Development uses `runc`. |

## How it works

### Steps and sessions

Each step of the coordinator or a thread is one run of `claude -p` or `codex exec` in its own container. A run sees one MCP server, the Zehin AI gateway.

- **Same provider.** The next step resumes the session of the CLI (`claude --resume`, `codex exec resume`).
- **Other provider.** The next step starts a new session from the server's briefing: the goal, the instructions, the memory, the state of each thread, the open requests and the most recent messages. The budget for recent messages is 40,000 characters. Older messages are available through the `read_history` tool.
- **Changed context.** When the goal, the instructions or the memory changed since the last step, the next prompt of a resumed session carries the new version.
- **A call that needs a decision.** The gateway answers the call at once with the text that the call waits. The model ends its turn and the step ends. After the owner's decision the server makes the call or drops it. Then it resumes the session with the outcome as the next prompt. Both CLIs get the same behavior.

### Provider sign-in and usage

- **Claude Code.** `claude setup-token` prints a token that is valid for one year. Each run gets it in an environment variable, so parallel runs cannot disturb it. The server reads plan usage from the `rate_limit_event` lines of the run output, before the limit and at the limit.
- **Codex.** The device code sign-in saves one `auth.json` on the server. Each conversation has its own `CODEX_HOME` with its own session files. Its `auth.json` is a link to the one shared file, so runs share the sign-in and cannot read the session files of another conversation. Codex locks the file while it writes. When two runs renew the sign-in at the same moment, one of them can fail. The server tries the step again. If the sign-in ended, a request asks the owner to sign in again. The server reads plan usage from the `token_count` records of the session file after each run.
- **At the limit.** The server ends the step and starts no new step on that provider until the reset time. Without a reset time it tries again every 15 minutes.

### Files

Each project has one tree of files and folders. The database holds the tree. The bytes of a file stay in `ZEHIN_DATA/projects/<project>/files/<id>`.

- **Paths.** A path uses `/`, for example `chat/2026-12/report.pdf`. A rename or a move changes the path and keeps the id, so a link to the file keeps working.
- **Names.** A name has 1 to 200 characters, at most 255 bytes and no `/`. A name is unique in its folder. A new file with a name that the folder already has gets a number, for example `report (2).pdf`.
- **Placement.** A file that the owner attaches to a message lands in `chat/<year-month>/`. A file that a thread delivers lands in `threads/<thread name>/`. An upload in Context lands at the top level or in the chosen folder.
- **Record.** Each file records its author (the owner, the coordinator or a thread), the step that wrote it, the time, and whether its content reads as text.
- **Limit.** One file can be 100 MB at most.

### Thread environments

A thread that runs code works in a [Sysbox](https://github.com/nestybox/sysbox) container. The container is not privileged. Its administrator has no rights on the server.

- The image holds Python, Node.js, Ruby, PHP, Java, Go, Rust, C and C++ build tools, Docker with Compose, PostgreSQL, Redis, Chromium for Playwright and git. `image/Dockerfile` sets the versions.
- Git inside the environment talks to the Git proxy of the server with a credential of that thread. Connector tokens stay on the server.
- The files of the project are under `/files`, read-only. The server updates the folder behind it with every change of a file, so a running environment sees the change at once. When the server starts, it compares the folder of every project with the database.
- When an environment does not start three times in a row, the server makes a new one and clones the repositories again with the commits that it saved. The thread reads a note about it. The old environment stays as the stopped container `zehin-env-<thread>-old` until the thread is resolved, so you can copy files out of it with `docker export`.
- **Limited** network access sends outbound requests through a proxy on the server. The proxy allows package registries, the provider of the CLI and the domains that the owner lists. **None** allows the provider of the CLI only. **Full** has no proxy.
- Sysbox shares the kernel of the server. It does not isolate as strongly as a virtual machine. [Its limits](https://github.com/nestybox/sysbox/blob/master/docs/user-guide/limitations.md)

### Webhooks

To receive an event, a service must reach `https://<your domain>/hooks/<account>`. Profile Settings, Connectors shows the address of each account.

| Service | Who can register the webhook                    |
| ------- | ----------------------------------------------- |
| GitHub  | A repository owner or admin                     |
| Jira    | A user with the Administer Jira permission      |
| Linear  | A workspace admin                               |
| Sentry  | A member who can create an internal integration |

### Notifications

| Client      | How an alert arrives | What it needs                                                                                 |
| ----------- | -------------------- | --------------------------------------------------------------------------------------------- |
| Desktop web | Web Push             | A browser with notifications allowed. Chrome must run in the background. Safari need not run. |
| Mobile web  | Web Push             | Notification permission. On iPhone and iPad, the web app must be on the Home Screen.          |
| Desktop app | Native notification  | The app must run. The system tray is enough. After Quit, no desktop notification arrives.     |

## License

[MIT](LICENSE)
