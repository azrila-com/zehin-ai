# The connector standard

A connector links Zehin AI to one service. Every connector lives in this folder, outside the core. A connector declares what it offers and adds itself to the registry. The core treats every connector the same way and holds no rule for a named service.

The core provides the registry, the gateway, the allowlist, requests, Inbox, the Settings sections, periodic checks and the webhook address.

## Add a connector

1. Create a package in `connectors/<name>`.
2. In its `init` function, call `connectors.Register` with a `connectors.Connector`.
3. Import the package in `server/connectors.go`.

To remove a connector, delete its import. The core runs without it.

`connectors/sample` is a complete connector with one read tool and one write tool. It needs no outside service. Build the server with `-tags sample` to include it.

## What a connector declares

| Field                    | Required | What it declares                                                                                                                                                                   | What the core does with it                                                                                                   |
| ------------------------ | -------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------- |
| `Name`, `Label`, `About` | Yes      | The identifier, the name that the owner sees and one line about the service.                                                                                                       | Lists the connector in the MCP Directory.                                                                                    |
| `Fields`                 | Yes      | The values that the owner enters to connect an account. A field with `Secret` is never displayed again. A field with `Guide` links a page that explains the value.                 | Shows the form and saves the account.                                                                                        |
| `Open`                   | Yes      | A function that connects to the service with one account and returns a `Session`.                                                                                                  | Calls it before the account is saved, and later for each project that uses the account.                                      |
| `Identify`               | No       | The name under which the account acts in the service.                                                                                                                              | Ignores events that the account caused itself.                                                                               |
| `Describe`               | No       | Where a call acts and its real content, taken from the inputs.                                                                                                                     | Shows both on the request card. Without it, the card shows the inputs.                                                       |
| `Separate`               | No       | True when each account is a different server with its own tools.                                                                                                                   | Gives each account its own tool names and its own permissions.                                                               |
| `Resource`               | No       | A resource type, for example repositories. `List` returns what the account can reach. `Targets` returns what a call reads or changes, or an error when the call cannot be limited. | Adds a selection section to project Settings, refuses a call to an unselected resource and uses the shared resource request. |
| `Events`                 | No       | How to verify a webhook delivery and how to read its identifier, kind and actor. `Given` is true when the service gives the secret.                                                | Gives each account a webhook address, verifies every delivery and handles the same delivery one time.                        |
| `Items`                  | No       | Things of the service that the owner can point at with `@`.                                                                                                                        | Offers them in the message box.                                                                                              |
| `Host`                   | No       | The address of a repository and the header that signs in to it.                                                                                                                    | Lets the Git proxy copy a selected repository and lets a code thread publish a branch.                                       |

A connector that declares no `Resource` gets no selection section and no resource request. A connector that declares no `Events` can only be checked on a schedule.

## Tools and labels

A `Session` lists the tools of one account and calls them.

Each tool has a `Name`, an optional plain `Title`, a `Description`, a JSON schema for its inputs and the `Read` label.

- `Read` is true for a tool that changes nothing. A read tool runs without a request when its connector is selected for the project.
- A tool without the label is a write tool. A write tool asks the owner unless the project's allowlist holds the connector and the tool.
- The connector sets the labels itself. A label that a remote server sends is not trusted.

## A custom MCP server

`connectors/custom` describes a custom MCP server with the same standard. It declares accounts and tools, sets `Separate` and gives its tools no label. Each tool of a custom server therefore asks before its first call.

## Connectors built on an MCP server

`connectors/bridge` turns an MCP client session into a `Session`. A connector gives it the address, the sign-in header and a function that sets the label of each tool. The function can also hide a tool. The bridge waits 30 seconds for the session and for the list of tools. It says in short words when the server refuses the sign-in, cannot be reached or does not answer.

| Connector | Built on                                                                                                                          | Sign-in                       | Resource type | Events                                        |
| --------- | --------------------------------------------------------------------------------------------------------------------------------- | ----------------------------- | ------------- | --------------------------------------------- |
| `github`  | [GitHub MCP Server](https://github.com/github/github-mcp-server)                                                                  | Personal access token         | Repositories  | Webhook, `X-Hub-Signature-256`                |
| `jira`    | [Atlassian MCP Server](https://support.atlassian.com/atlassian-ai-gateway/docs/get-started-with-the-atlassian-remote-mcp-server/) | Email and scoped API token    | None          | Admin webhook, `X-Hub-Signature`              |
| `linear`  | [Linear MCP Server](https://linear.app/docs/mcp)                                                                                  | API key                       | None          | Webhook, `Linear-Signature`                   |
| `sentry`  | [Sentry MCP Server](https://mcp.sentry.dev/)                                                                                      | Personal token                | None          | Internal integration, `Sentry-Hook-Signature` |
| `custom`  | A server that the owner adds by address or by command                                                                             | Headers or environment values | None          | None                                          |
