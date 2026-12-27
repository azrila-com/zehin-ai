// Invented text that has the shape of real work: Markdown answers, reports, tool calls.
// Every name, repository and address in this file is made up.

const subjects = [
  "the upload handler",
  "the session middleware",
  "the invoice export",
  "the search index",
  "the retry queue",
  "the settings page",
  "the webhook receiver",
  "the migration",
  "the cache layer",
  "the import job",
  "the rate limiter",
  "the notification service",
  "the report builder",
  "the billing cron",
  "the audit log",
  "the image resizer",
]

const verbs = [
  "now validates",
  "no longer blocks",
  "reads",
  "writes",
  "retries",
  "skips",
  "logs",
  "rejects",
  "normalizes",
  "batches",
  "caches",
  "streams",
]

const objects = [
  "empty payloads",
  "requests without a tenant",
  "rows older than 30 days",
  "the second page of results",
  "duplicate deliveries",
  "files above the size limit",
  "tokens that expired",
  "partial writes",
  "the default locale",
  "records with a missing owner",
  "events that arrive out of order",
  "the fallback currency",
]

const reasons = [
  "because the old path returned 500 on a timeout",
  "so that the list stays stable while it loads",
  "which removes one query for each row",
  "because the test for it was flaky on CI",
  "so the worker can resume after a restart",
  "which keeps the response below 200 ms",
  "because two requests could race on the same key",
  "so that a retry does not send the email twice",
]

const files = [
  "api/handlers/upload.go",
  "api/handlers/invoices.go",
  "api/middleware/session.go",
  "internal/queue/retry.go",
  "internal/search/index.go",
  "internal/billing/cron.go",
  "web/src/pages/settings.tsx",
  "web/src/components/table.tsx",
  "web/src/hooks/use-search.ts",
  "migrations/0042_invoice_totals.sql",
  "internal/cache/store.go",
  "internal/notify/sender.go",
]

const identifiers = [
  "RetryPolicy",
  "parseTenant",
  "InvoiceTotals",
  "useSearch",
  "flushBatch",
  "SessionStore",
  "normalizeLocale",
  "withTimeout",
  "enqueueDelivery",
  "resizeImage",
]

const threadTopics = [
  "Upload size limit",
  "Invoice export totals",
  "Flaky search test",
  "Session expiry bug",
  "Retry queue metrics",
  "Settings page redesign",
  "Webhook signature check",
  "Slow report query",
  "Cache invalidation",
  "Import job resume",
  "Rate limit headers",
  "Notification batching",
  "Audit log retention",
  "Image resizer memory",
  "Billing cron drift",
  "Locale fallback",
  "Pagination cursor",
  "Tenant isolation review",
  "Dependency upgrade",
  "Release checklist",
  "Error page copy",
  "Dark mode contrast",
  "Mobile table layout",
  "Export to CSV",
  "API changelog",
  "Onboarding emails",
  "Search ranking",
  "Background sync",
]

const snippets = {
  go: [
    `func (q *Queue) Retry(ctx context.Context, id string) error {
	job, err := q.store.Load(ctx, id)
	if err != nil {
		return fmt.Errorf("load job %s: %w", id, err)
	}

	if job.Attempts >= q.policy.Max {
		return ErrGaveUp
	}

	job.Attempts++
	job.NextAt = q.clock.Now().Add(q.policy.Delay(job.Attempts))

	return q.store.Save(ctx, job)
}`,
    `type RetryPolicy struct {
	Max   int
	Base  time.Duration
	Limit time.Duration
}

func (p RetryPolicy) Delay(attempt int) time.Duration {
	delay := p.Base << (attempt - 1)
	if delay > p.Limit {
		return p.Limit
	}

	return delay
}`,
    `rows, err := tx.Query(ctx, selectTotals, tenant, from, to)
if err != nil {
	return nil, err
}
defer rows.Close()

for rows.Next() {
	var total InvoiceTotals
	if err := rows.Scan(&total.Currency, &total.Net, &total.Tax); err != nil {
		return nil, err
	}

	totals = append(totals, total)
}`,
  ],
  ts: [
    `export function useSearch(query: string) {
  const deferred = useDeferredValue(query)

  return useQuery({
    queryKey: ["search", deferred],
    queryFn: ({ signal }) => search(deferred, { signal }),
    enabled: deferred.length > 1,
  })
}`,
    `const columns: Column<Invoice>[] = [
  { key: "number", label: "Number", width: 120 },
  { key: "customer", label: "Customer" },
  { key: "total", label: "Total", align: "end", format: money },
  { key: "dueAt", label: "Due", format: shortDate },
]`,
  ],
  sql: [
    `select currency, sum(net) as net, sum(tax) as tax
from invoices
where tenant_id = $1 and issued_at >= $2 and issued_at < $3
group by currency
order by currency;`,
    `create index concurrently invoices_tenant_issued
    on invoices (tenant_id, issued_at desc);`,
  ],
  sh: [
    `go test ./internal/queue/... -run TestRetry -count=20
pnpm --filter web test -- table`,
    `git switch -c fix/upload-size-limit
go vet ./... && go test ./...`,
  ],
  diff: [
    `--- a/internal/queue/retry.go
+++ b/internal/queue/retry.go
@@ -41,7 +41,10 @@ func (q *Queue) Retry(ctx context.Context, id string) error {
-	job.NextAt = time.Now().Add(time.Minute)
+	job.Attempts++
+	job.NextAt = q.clock.Now().Add(q.policy.Delay(job.Attempts))
+
+	return q.store.Save(ctx, job)
 }`,
  ],
}

const shellOutputs = [
  "ok  \tacme/atlas/internal/queue\t0.412s\nok  \tacme/atlas/internal/search\t1.038s\nok  \tacme/atlas/internal/billing\t0.227s\n",
  "PASS\ncoverage: 81.4% of statements\n",
  " M internal/queue/retry.go\n M internal/queue/retry_test.go\n?? internal/queue/policy.go\n",
  "✓ 48 tests passed (2.31s)\n",
  "internal/search/index.go:118:6: declared and not used: cursor\n",
]

export function createWriter(random) {
  const { pick, int, chance, some } = random

  function sentence() {
    const start = `${capitalize(pick(subjects))} ${pick(verbs)} ${pick(objects)}`

    return chance(0.45) ? `${start}, ${pick(reasons)}.` : `${start}.`
  }

  function paragraph(sentences = int(2, 4)) {
    return Array.from({ length: sentences }, sentence).join(" ")
  }

  function code(language = pick(Object.keys(snippets))) {
    return `\`\`\`${language}\n${pick(snippets[language])}\n\`\`\``
  }

  function bullets(count = int(3, 6)) {
    return Array.from({ length: count }, () => {
      const text = `${capitalize(pick(subjects))} ${pick(verbs)} ${pick(objects)}`

      return chance(0.4) ? `- \`${pick(files)}\`: ${text.toLowerCase()}.` : `- ${text}.`
    }).join("\n")
  }

  function numbered(count = int(3, 5)) {
    return Array.from({ length: count }, (_, index) => `${index + 1}. ${sentence()}`).join("\n")
  }

  function table(rows = int(3, 7)) {
    const lines = ["| Case | Before | After | Note |", "| --- | ---: | ---: | --- |"]

    for (let index = 0; index < rows; index++) {
      lines.push(
        `| ${pick(objects)} | ${int(120, 2400)} ms | ${int(20, 400)} ms | \`${pick(identifiers)}\` ${pick(verbs)} it |`,
      )
    }

    return lines.join("\n")
  }

  function link() {
    return `[pull request ${int(40, 480)}](https://code.example.com/acme/atlas/pull/${int(40, 480)})`
  }

  // An answer of the coordinator in Chat.
  function answer(size = pick(["short", "short", "medium", "medium", "medium", "long"])) {
    if (size === "short") return chance(0.5) ? sentence() : paragraph(2)

    const parts = [paragraph(int(1, 3))]

    if (chance(0.7)) parts.push(bullets())
    if (chance(0.35)) parts.push(code())
    if (size === "long") {
      parts.push(`## ${capitalize(pick(threadTopics))}`, paragraph(3), numbered())
      if (chance(0.6)) parts.push(table())
      if (chance(0.6)) parts.push(code(), paragraph(2))
      parts.push(`**Next:** ${sentence()} See ${link()}.`)
    } else if (chance(0.4)) {
      parts.push(`**Next:** ${sentence()}`)
    }

    return parts.join("\n\n")
  }

  // A report of a thread: longer than an answer, with headings, lists, code and a table.
  function report(size = pick(["medium", "medium", "long", "long", "huge"])) {
    const parts = [`**Conclusion.** ${paragraph(2)}`]

    parts.push("## What I found", bullets(int(3, 6)))
    if (size !== "medium" || chance(0.5)) parts.push(code())
    parts.push("## What changed", numbered(int(2, 5)))

    if (size !== "medium") {
      parts.push(table(int(4, 8)), "## How to verify", code("sh"), paragraph(2))
    }

    if (size === "huge") {
      for (let index = 0; index < int(3, 5); index++) {
        parts.push(`### ${capitalize(pick(threadTopics))}`, paragraph(int(2, 4)), bullets(int(3, 5)), code())
      }

      parts.push(table(int(6, 10)))
    }

    parts.push(`**Still open:** ${sentence()} The work is on ${link()}.`)

    return parts.join("\n\n")
  }

  // An assignment that the coordinator gives to a thread. A real one is a full brief:
  // one in three is short, the others have several thousand characters.
  function assignment() {
    const parts = [`${capitalize(pick(threadTopics))}: ${paragraph(2)}`, "# What to do", numbered(int(3, 5))]

    if (!chance(0.33)) {
      parts.push("# Request from the owner", paragraph(int(2, 4)), "# What to find out")

      for (let index = 0; index < int(3, 6); index++)
        parts.push(`${index + 1}. ${paragraph(int(2, 4))}`, bullets(int(2, 5)))

      parts.push("# Measure", paragraph(int(3, 6)), bullets(int(3, 6)))
    }

    parts.push("# Limits", bullets(int(2, 4)), "# Report", sentence())

    return parts.join("\n\n")
  }

  // A message of the owner. It is plain text and mostly short.
  function request() {
    const kind = int(1, 10)

    if (kind <= 5) return sentence()
    if (kind <= 8) return paragraph(2)

    return `${paragraph(2)}\n\n${paragraph(int(1, 3))}`
  }

  function topic(index) {
    return threadTopics[index % threadTopics.length] + (index >= threadTopics.length ? ` ${index + 1}` : "")
  }

  // One tool call of a thread that runs code, as the provider reports it.
  function shellCall(id, large) {
    const kind = int(1, 10)

    if (kind <= 4) {
      const command = pick(["go test ./...", "git status --short", "pnpm test", "go vet ./...", "rg -n RetryPolicy"])

      return {
        id,
        name: "Bash",
        input: { command, description: sentence() },
        output: filled(pick(shellOutputs), int(200, 3800)),
      }
    }

    if (kind <= 7) {
      return { id, name: "Read", input: { file_path: `/work/atlas/${pick(files)}` }, output: source(int(800, 3900)) }
    }

    if (kind <= 9) {
      return {
        id,
        name: "Edit",
        input: {
          file_path: `/work/atlas/${pick(files)}`,
          old_string: source(int(80, 600)),
          new_string: source(int(80, 900)),
        },
        output: "The file was updated.",
      }
    }

    return {
      id,
      name: "Write",
      input: { file_path: `/work/atlas/${pick(files)}`, content: source(large ? int(6000, 30000) : int(600, 5000)) },
      output: "The file was written.",
    }
  }

  // One tool call of the coordinator: tools of the gateway and of connectors.
  function gatewayCall(id, threads) {
    const kind = int(1, 10)
    const thread = threads.length > 0 ? pick(threads) : null

    if (kind <= 3 && thread) {
      return { id, name: "read_thread", input: { thread: thread.id }, output: filled(report("medium"), 3900) }
    }
    if (kind <= 5 && thread) {
      return { id, name: "message_thread", input: { thread: thread.id, message: paragraph(3) }, output: "Sent." }
    }
    if (kind <= 6) return { id, name: "list_threads", input: {}, output: filled(bullets(8), 1500) }
    if (kind <= 8) {
      return {
        id,
        name: "github__pull_request_read",
        input: { owner: "acme", repo: "atlas", pullNumber: int(40, 480) },
        output: filled(report("medium"), 3900),
      }
    }

    return { id, name: "read_history", input: { before: int(100, 9000) }, output: filled(paragraph(12), 3900) }
  }

  function source(length) {
    let text = ""
    while (text.length < length) text += `${pick(snippets[pick(["go", "ts", "sql"])])}\n\n`

    return text.slice(0, length)
  }

  function filled(text, length) {
    let result = text
    while (result.length < length) result += `${sentence()}\n`

    return result.slice(0, length)
  }

  function summary(calls) {
    const counts = new Map()

    for (const call of calls) {
      const title = call.name.replaceAll("_", " ")
      counts.set(title, (counts.get(title) ?? 0) + 1)
    }

    return [...counts]
      .map(([title, count]) => (count > 1 ? `${title} ×${count}` : title))
      .join(", ")
      .slice(0, 200)
  }

  return {
    sentence,
    paragraph,
    bullets,
    answer,
    report,
    assignment,
    request,
    topic,
    shellCall,
    gatewayCall,
    summary,
    some,
  }
}

function capitalize(text) {
  return text.charAt(0).toUpperCase() + text.slice(1)
}
