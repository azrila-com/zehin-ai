package core

import (
	"bufio"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/azrila-com/zehin-ai/server/box"
	"github.com/azrila-com/zehin-ai/server/db"
	"github.com/azrila-com/zehin-ai/server/events"
	"github.com/azrila-com/zehin-ai/server/providers"
)

const (
	maxAttempts = 3
	runUser     = "1000:1000"
)

type conversation struct {
	project uuid.UUID
	thread  *uuid.UUID
}

type subject struct {
	conv    conversation
	project db.Project
	thread  *db.Thread
}

type run struct {
	subject
	step    db.Step
	token   string
	resumed bool

	server  *mcp.Server
	titles  map[string]string
	process *box.Process
	stopped atomic.Bool

	mu      sync.Mutex
	text    strings.Builder
	shown   int
	log     []providers.Call
	session string
	outcome *providers.Outcome
}

var errNothing = errors.New("nothing to read")

func (v conversation) resource() string {
	if v.thread != nil {
		return path(v.project, "/threads/"+v.thread.String())
	}

	return path(v.project, "/chat")
}

func (s subject) sessions() (claude, codex, last *string) {
	if s.thread != nil {
		return s.thread.ClaudeSession, s.thread.CodexSession, s.thread.LastProvider
	}

	return s.project.ClaudeSession, s.project.CodexSession, s.project.LastProvider
}

func (c *Core) wake(conv conversation) {
	go func() {
		if err := c.start(context.Background(), conv); err != nil {
			slog.Error("step did not start", "project", conv.project, "error", err)
		}
	}()
}

func (c *Core) wakeAll(ctx context.Context) error {
	waiting, err := c.queries.UnreadConversations(ctx)
	if err != nil {
		return err
	}

	for _, row := range waiting {
		c.wake(conversation{project: row.ProjectID, thread: row.ThreadID})
	}

	return nil
}

func (c *Core) start(ctx context.Context, conv conversation) error {
	who, err := c.subject(ctx, conv)
	if err != nil || who.project.ArchivedAt != nil {
		return err
	}

	choice := who.choice()

	runner, limited, err := c.providers.Runner(ctx, choice.Provider)
	if errors.Is(err, providers.ErrNotReady) {
		return c.askSignIn(ctx, who, choice.Provider)
	}
	if err != nil {
		return err
	}

	if limited != nil && limited.After(time.Now()) {
		return c.waitForLimit(ctx, who, runner.Label, *limited)
	}

	var step db.Step
	var inputs []input

	err = pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		queries := c.queries.WithTx(tx)

		inputs, err = unread(ctx, queries, conv)
		if err != nil {
			return err
		}
		if len(inputs) == 0 {
			return errNothing
		}

		step, err = queries.StartStep(ctx, db.StartStepParams{
			ProjectID: conv.project,
			ThreadID:  conv.thread,
			Provider:  choice.Provider,
			Model:     choice.Model,
			Effort:    choice.Effort,
			Attempt:   c.attempt(ctx, queries, conv),
		})
		if err != nil {
			return err
		}

		if err := queries.ReadMessages(ctx, db.ReadMessagesParams{ProjectID: conv.project, ThreadID: conv.thread, StepID: &step.ID}); err != nil {
			return err
		}

		if err := queries.ReadNotices(ctx, db.ReadNoticesParams{ProjectID: conv.project, ThreadID: conv.thread, StepID: &step.ID}); err != nil {
			return err
		}

		return queries.SetStepThreads(ctx, step.ID)
	})
	if errors.Is(err, errNothing) || isDuplicate(err) {
		return nil
	}
	if err != nil {
		return err
	}

	if who.thread != nil {
		c.queries.ReopenThread(ctx, who.thread.ID)
		c.queries.SetThreadWaiting(ctx, db.SetThreadWaitingParams{ID: who.thread.ID})
		c.changedThreads(conv.project)
	}

	obsolete := "A new step started."
	c.queries.CloseFailureRequests(ctx, db.CloseFailureRequestsParams{ProjectID: conv.project, ThreadID: conv.thread, Outcome: &obsolete})

	c.changed(conv)
	go c.execute(&run{subject: who, step: step, token: newToken()}, runner, inputs)

	return nil
}

func (c *Core) execute(r *run, runner providers.Runner, inputs []input) {
	ctx := context.Background()

	server, problems := c.serve(ctx, r)
	r.server = server

	c.runs.Store(r.token, r)
	c.live.Store(r.step.ID, r)
	defer c.runs.Delete(r.token)
	defer c.live.Delete(r.step.ID)

	claude, codex, last := r.sessions()
	session := claude
	if runner.Name == "codex" {
		session = codex
	}

	r.resumed = session != nil && last != nil && *last == runner.Name
	if !r.resumed {
		fresh := uuid.New().String()
		session = &fresh
	}

	knowledge := c.knowledge(ctx, r.project)

	launch := providers.Launch{
		Model:   r.step.Model,
		Effort:  r.step.Effort,
		Session: *session,
		Resume:  r.resumed,
		System:  c.system(r.subject, knowledge),
		Gateway: c.config.Gateway + "/mcp",
		Token:   r.token,
		Shell:   r.thread != nil && r.thread.Environment,
	}

	prompt := c.prompt(ctx, r.subject, inputs, !r.resumed)
	for _, problem := range problems {
		prompt += "\nNote from the server:\n" + problem + "\n"
	}
	if r.resumed && c.contextChanged(ctx, r, knowledge) {
		prompt = "# Project context changed\nThis version replaces the earlier one." + knowledge + "\n" + prompt
	}

	process, err := c.launch(ctx, r, runner, launch, prompt)
	if err != nil {
		c.finish(ctx, r, runner, &providers.Outcome{Kind: providers.Failed, Error: err.Error()})
		return
	}

	r.process = process
	c.follow(ctx, r, runner)

	code, stderr, _ := process.Wait(ctx)
	if launch.Shell {
		c.leaveEnvironment(ctx, r)
	}
	if r.outcome == nil {
		problem := fmt.Sprintf("%s ended with exit code %d. %s", runner.Label, code, strings.TrimSpace(stderr))
		r.outcome = &providers.Outcome{Kind: runner.Kind(problem), Error: problem}
	}

	if runner.After != nil && r.session != "" {
		for _, event := range runner.After(c.stateFolder(r.conv), r.session) {
			c.providers.Report(ctx, runner.Name, event)
		}
	}

	c.finish(ctx, r, runner, r.outcome)
}

func (c *Core) contextChanged(ctx context.Context, r *run, knowledge string) bool {
	sum := sha256.Sum256([]byte(knowledge))
	digest := hex.EncodeToString(sum[:])

	earlier, err := c.queries.LastContext(ctx, db.LastContextParams{ProjectID: r.conv.project, ThreadID: r.conv.thread, Seq: r.step.Seq})
	c.queries.SetStepContext(ctx, db.SetStepContextParams{ID: r.step.ID, Context: digest})

	return err == nil && earlier != digest
}

func (c *Core) launch(ctx context.Context, r *run, runner providers.Runner, launch providers.Launch, prompt string) (*box.Process, error) {
	state := c.stateFolder(r.conv)
	for _, folder := range []string{"work", "claude", "codex"} {
		if err := os.MkdirAll(filepath.Join(state, folder), 0o755); err != nil {
			return nil, err
		}
		os.Chown(filepath.Join(state, folder), 1000, 1000)
	}

	if err := runner.Prepare(state, launch); err != nil {
		return nil, err
	}

	command := runner.Command(launch)

	spec := box.Spec{
		Image:   c.config.RunImage,
		Command: append([]string{runner.Binary}, command.Args...),
		Env:     command.Env,
		Dir:     "/state/work",
		User:    runUser,
		Input:   prompt,
		Labels:  map[string]string{"zehin.step": r.step.ID.String()},
		Mounts:  append([]box.Mount{{Source: state, Target: "/state"}}, runner.Mounts...),
	}

	if launch.Shell {
		return c.launchInEnvironment(ctx, r, spec)
	}

	spec.Env = append(spec.Env, "HOME=/state")
	return c.box.Run(ctx, spec)
}

func (c *Core) follow(ctx context.Context, r *run, runner providers.Runner) {
	lines := bufio.NewScanner(r.process.Output)
	lines.Buffer(make([]byte, 64*1024), 32<<20)

	for lines.Scan() {
		for _, event := range runner.Parse(lines.Bytes()) {
			c.providers.Report(ctx, runner.Name, event)
			c.record(ctx, r, event)
		}
	}
}

func (c *Core) record(ctx context.Context, r *run, event providers.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()

	switch {
	case event.Session != "":
		r.session = event.Session

	case event.Reset:
		r.text.Reset()
		r.shown = 0
		c.events.Publish(events.Output{Step: r.step.ID, Reset: true})

	case event.Text != "":
		r.text.WriteString(event.Text)

		if text := r.text.String(); !strings.HasPrefix(silent, text) {
			c.events.Publish(events.Output{Step: r.step.ID, Text: text[r.shown:]})
			r.shown = len(text)
		}

	case event.Tool != nil:
		r.keep(*event.Tool)

		log, _ := json.Marshal(r.log)
		c.queries.SaveStepProgress(ctx, db.SaveStepProgressParams{ID: r.step.ID, Output: r.text.String(), Log: log})
		c.changed(r.conv)

	case event.Done != nil:
		r.outcome = event.Done
		if event.Done.Kind == providers.Failed && r.text.Len() == 0 && r.session == "" {
			r.process.Stop(ctx)
		}
	}
}

func (r *run) written() string {
	r.mu.Lock()
	defer r.mu.Unlock()

	if text := r.text.String(); !strings.HasPrefix(silent, text) {
		return text
	}

	return ""
}

func (r *run) keep(call providers.Call) {
	for i := range r.log {
		if r.log[i].ID == call.ID && call.Name == "" {
			r.log[i].Output = shorten(call.Output, 4000)
			return
		}
	}

	r.log = append(r.log, call)
}

func (c *Core) finish(ctx context.Context, r *run, runner providers.Runner, outcome *providers.Outcome) {
	if r.session != "" {
		c.saveSession(ctx, r, runner.Name)
	}

	verdict := r.verdict(outcome)

	switch verdict {
	case "stopped":
		c.end(ctx, r, "stopped", "", nil)

	case "done":
		c.deliver(ctx, r, cmp.Or(outcome.Text, r.written()))

	case "limited":
		c.requeue(ctx, r, "limited", outcome.Error)
		c.providers.Report(ctx, runner.Name, providers.Event{Limited: true})

	case "signed-out":
		c.requeue(ctx, r, "failed", outcome.Error)
		c.askSignIn(ctx, r.subject, runner.Name)

	case "lost":
		c.forgetSession(ctx, r)
		c.requeue(ctx, r, "retry", outcome.Error)

	case "retry":
		c.requeue(ctx, r, "retry", outcome.Error)
		time.Sleep(time.Duration(r.step.Attempt) * 5 * time.Second)

	case "failed":
		c.requeue(ctx, r, "failed", outcome.Error)
		c.open(ctx, r.conv, &r.step.ID, "failure", "A step failed "+fmt.Sprint(maxAttempts)+" times", Payload{Error: outcome.Error})
	}

	repeats := verdict == "lost" || verdict == "retry" || verdict == "limited"
	if r.thread == nil && r.project.Restoring && !repeats {
		c.finishRestore(ctx, r.project.ID)
	}

	if verdict != "signed-out" && verdict != "failed" {
		c.wake(r.conv)
	}
}

func (r *run) verdict(outcome *providers.Outcome) string {
	switch {
	case r.stopped.Load():
		return "stopped"
	case outcome.Error == "":
		return "done"
	case outcome.Kind == providers.Limited:
		return "limited"
	case outcome.Kind == providers.SignedOut:
		return "signed-out"
	case r.resumed && strings.Contains(strings.ToLower(outcome.Error), "no conversation found"):
		return "lost"
	case r.step.Attempt < maxAttempts:
		return "retry"
	}

	return "failed"
}

func (c *Core) deliver(ctx context.Context, r *run, text string) {
	text = strings.TrimSpace(text)
	c.end(ctx, r, "done", text, nil)

	if text == "" || text == silent {
		return
	}

	author := "coordinator"
	if r.thread != nil {
		author = "thread"
	}

	c.post(ctx, r, r.conv, author, text)

	if r.thread != nil {
		c.leaveAbout(ctx, *r.thread, fmt.Sprintf("Thread %q (%s) reported:\n%s", r.thread.Name, r.thread.ID, text))
		c.wake(conversation{project: r.conv.project})
	}
}

func (c *Core) post(ctx context.Context, r *run, conv conversation, author, text string) {
	c.queries.SaveMessage(ctx, db.SaveMessageParams{
		ID:        uuid.New(),
		ProjectID: conv.project,
		ThreadID:  conv.thread,
		Author:    author,
		Body:      text,
		Quotes:    json.RawMessage("[]"),
		Mentions:  json.RawMessage("[]"),
		StepID:    &r.step.ID,
	})
	c.changed(conv)
}

func (c *Core) requeue(ctx context.Context, r *run, state, problem string) {
	c.queries.RequeueMessages(ctx, &r.step.ID)
	c.queries.RequeueNotices(ctx, &r.step.ID)

	c.end(ctx, r, state, "", &problem)
}

func (c *Core) end(ctx context.Context, r *run, state, text string, problem *string) {
	r.mu.Lock()
	log, _ := json.Marshal(append([]providers.Call{}, r.log...))
	if text == "" {
		text = r.text.String()
	}
	r.mu.Unlock()

	err := c.queries.EndStep(ctx, db.EndStepParams{
		ID:      r.step.ID,
		State:   state,
		Summary: r.summary(),
		Output:  text,
		Log:     log,
		Error:   problem,
	})
	if err != nil {
		slog.Error("step did not end", "step", r.step.ID, "error", err)
	}

	c.changed(r.conv)
	c.changedThreads(r.conv.project)
}

func (c *Core) stop(ctx context.Context, conv conversation) bool {
	step, err := c.queries.RunningStep(ctx, db.RunningStepParams{ProjectID: conv.project, ThreadID: conv.thread})
	if err != nil {
		return false
	}

	live, running := c.live.Load(step.ID)
	if !running {
		return false
	}

	live.(*run).halt(ctx)
	return true
}

func (r *run) halt(ctx context.Context) {
	r.stopped.Store(true)

	if r.process != nil {
		r.process.Stop(ctx)
	}
}

func (c *Core) recover(ctx context.Context) error {
	interrupted, err := c.queries.RunningSteps(ctx)
	if err != nil {
		return err
	}

	problem := "The server restarted while this step was running."
	for _, step := range interrupted {
		c.queries.RequeueMessages(ctx, &step.ID)
		c.queries.RequeueNotices(ctx, &step.ID)
		c.queries.EndStep(ctx, db.EndStepParams{ID: step.ID, State: "retry", Output: step.Output, Log: step.Log, Error: &problem})
	}

	return nil
}

func (c *Core) tell(ctx context.Context, conv conversation, text string) {
	c.leave(ctx, conv, text)
	c.wake(conv)
}

func (c *Core) leave(ctx context.Context, conv conversation, text string) {
	c.notice(ctx, db.AddNoticeParams{ProjectID: conv.project, ThreadID: conv.thread, Body: text})
}

func (c *Core) leaveAbout(ctx context.Context, thread db.Thread, text string) {
	c.notice(ctx, db.AddNoticeParams{ProjectID: thread.ProjectID, About: &thread.ID, Body: text})
}

func (c *Core) notice(ctx context.Context, notice db.AddNoticeParams) {
	if err := c.queries.AddNotice(ctx, notice); err != nil {
		slog.Error("notice was not saved", "error", err)
	}
}

func (c *Core) subject(ctx context.Context, conv conversation) (subject, error) {
	who := subject{conv: conv}

	project, err := c.queries.Project(ctx, conv.project)
	if err != nil {
		return who, err
	}
	who.project = project

	if conv.thread != nil {
		thread, err := c.queries.Thread(ctx, *conv.thread)
		if err != nil {
			return who, err
		}
		who.thread = &thread
	}

	return who, nil
}

func (who subject) choice() providers.Choice {
	if who.thread == nil {
		return coordinatorOf(who.project)
	}

	if own := choiceOf(who.thread.Provider, who.thread.Model, who.thread.Effort); own != nil {
		return *own
	}

	if shared := choiceOf(who.project.ThreadProvider, who.project.ThreadModel, who.project.ThreadEffort); shared != nil {
		return *shared
	}

	return coordinatorOf(who.project)
}

func (c *Core) attempt(ctx context.Context, queries *db.Queries, conv conversation) int32 {
	last, err := queries.LastStep(ctx, db.LastStepParams{ProjectID: conv.project, ThreadID: conv.thread})
	if err != nil || last.State != "retry" {
		return 1
	}

	return last.Attempt + 1
}

func (c *Core) saveSession(ctx context.Context, r *run, provider string) {
	claude, codex, _ := r.sessions()
	if provider == "claude" {
		claude = &r.session
	} else {
		codex = &r.session
	}

	if r.thread != nil {
		c.queries.SetThreadSession(ctx, db.SetThreadSessionParams{ID: r.thread.ID, ClaudeSession: claude, CodexSession: codex, LastProvider: &provider})
		return
	}

	c.queries.SetProjectSession(ctx, db.SetProjectSessionParams{ID: r.project.ID, ClaudeSession: claude, CodexSession: codex, LastProvider: &provider})
}

func (c *Core) forgetSession(ctx context.Context, r *run) {
	if r.thread != nil {
		c.queries.SetThreadSession(ctx, db.SetThreadSessionParams{ID: r.thread.ID})
		return
	}

	c.queries.SetProjectSession(ctx, db.SetProjectSessionParams{ID: r.project.ID})
}

func (c *Core) askSignIn(ctx context.Context, who subject, provider string) error {
	open, err := c.queries.OpenRequests(ctx, who.conv.project)
	if err != nil {
		return err
	}

	for _, request := range presentRequests(open) {
		if request.Kind == "sign-in" && request.Payload.Provider == provider {
			return nil
		}
	}

	label := c.providers.Label(provider)
	_, err = c.open(ctx, who.conv, nil, "sign-in", "Sign in to "+label+" again", Payload{Provider: provider})

	return err
}

func (c *Core) waitForLimit(ctx context.Context, who subject, label string, until time.Time) error {
	if who.thread != nil {
		reason := label + " reached its usage limit."
		c.queries.SetThreadWaiting(ctx, db.SetThreadWaitingParams{ID: who.thread.ID, WaitingOn: &reason, WaitingUntil: &until})
		c.changedThreads(who.conv.project)
	}

	time.AfterFunc(time.Until(until)+time.Second, func() {
		c.providers.ClearLimit(context.Background(), who.choice().Provider)

		if who.thread != nil {
			c.queries.SetThreadWaiting(context.Background(), db.SetThreadWaitingParams{ID: who.thread.ID})
		}

		c.wake(who.conv)
	})

	return nil
}

func (c *Core) changed(conv conversation) {
	c.events.Changed(conv.resource())
}

func (c *Core) stateFolder(conv conversation) string {
	folder := filepath.Join(c.config.Data, "projects", conv.project.String())

	if conv.thread != nil {
		return filepath.Join(folder, "threads", conv.thread.String())
	}

	return filepath.Join(folder, "coordinator")
}

func (r *run) summary() string {
	counts := map[string]int{}
	var order []string

	for _, call := range r.log {
		if call.Name == "" || onThreads[call.Name] {
			continue
		}

		title := cmp.Or(r.titles[call.Name], strings.ReplaceAll(call.Name, "_", " "))

		if counts[title] == 0 {
			order = append(order, title)
		}
		counts[title]++
	}

	parts := make([]string, len(order))
	for i, title := range order {
		parts[i] = title
		if counts[title] > 1 {
			parts[i] += fmt.Sprintf(" ×%d", counts[title])
		}
	}

	return shorten(strings.Join(parts, ", "), 200)
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return line
}

func shorten(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}

	return string(runes[:limit]) + "…"
}

func isDuplicate(err error) bool {
	var problem interface{ SQLState() string }

	return errors.As(err, &problem) && problem.SQLState() == "23505"
}
