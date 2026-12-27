package box

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"io"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

type Box struct {
	docker  *client.Client
	network string
}

type Mount struct {
	Source   string
	Target   string
	ReadOnly bool
}

type Spec struct {
	Name    string
	Network string
	Image   string
	Command []string
	Env     []string
	Dir     string
	User    string
	Mounts  []Mount
	Runtime string
	Labels  map[string]string
	Input   string
	TTY     bool
	Columns uint
	Rows    uint
	Keep    bool
}

type Process struct {
	Output io.Reader
	Input  io.WriteCloser

	box    *Box
	id     string
	exec   string
	mark   string
	user   string
	stderr *bytes.Buffer
	done   chan struct{}
}

func New(network string) (*Box, error) {
	docker, err := client.New(client.FromEnv)
	if err != nil {
		return nil, err
	}

	return &Box{docker: docker, network: network}, nil
}

func (b *Box) Run(ctx context.Context, spec Spec) (*Process, error) {
	id, err := b.Create(ctx, spec)
	if err != nil {
		return nil, err
	}

	stream, err := b.docker.ContainerAttach(ctx, id, client.ContainerAttachOptions{Stream: true, Stdin: true, Stdout: true, Stderr: true})
	if err != nil {
		b.Remove(ctx, id)
		return nil, err
	}

	if _, err := b.docker.ContainerStart(ctx, id, client.ContainerStartOptions{}); err != nil {
		stream.Close()
		b.Remove(ctx, id)
		return nil, err
	}

	process := b.follow(stream.HijackedResponse, spec)
	process.id = id

	return process, nil
}

func (b *Box) Exec(ctx context.Context, id string, spec Spec) (*Process, error) {
	mark := "/tmp/.step-" + rand.Text()

	created, err := b.docker.ExecCreate(ctx, id, client.ExecCreateOptions{
		User:         spec.User,
		TTY:          spec.TTY,
		AttachStdin:  true,
		AttachStdout: true,
		AttachStderr: true,
		Env:          spec.Env,
		WorkingDir:   spec.Dir,
		Cmd:          append([]string{"sh", "-c", `echo $$ > "$0"; exec "$@"`, mark}, spec.Command...),
	})
	if err != nil {
		return nil, err
	}

	stream, err := b.docker.ExecAttach(ctx, created.ID, client.ExecAttachOptions{TTY: spec.TTY})
	if err != nil {
		return nil, err
	}

	process := b.follow(stream.HijackedResponse, spec)
	process.id = id
	process.exec = created.ID
	process.mark = mark
	process.user = spec.User

	return process, nil
}

func (b *Box) Do(ctx context.Context, id string, spec Spec) (string, error) {
	process, err := b.Exec(ctx, id, spec)
	if err != nil {
		return "", err
	}

	output, _ := io.ReadAll(process.Output)

	code, stderr, err := process.Wait(ctx)
	if err == nil && code != 0 {
		err = fmt.Errorf("exit code %d: %s%s", code, output, stderr)
	}

	return string(output), err
}

func (b *Box) Create(ctx context.Context, spec Spec) (string, error) {
	if err := b.pull(ctx, spec.Image); err != nil {
		return "", err
	}

	mounts := make([]mount.Mount, len(spec.Mounts))
	for i, bound := range spec.Mounts {
		mounts[i] = mount.Mount{Type: mount.TypeBind, Source: bound.Source, Target: bound.Target, ReadOnly: bound.ReadOnly}
	}

	init := true
	options := client.ContainerCreateOptions{
		Name: spec.Name,
		Config: &container.Config{
			Image:        spec.Image,
			Entrypoint:   spec.Command[:1],
			Cmd:          spec.Command[1:],
			Env:          spec.Env,
			WorkingDir:   spec.Dir,
			User:         spec.User,
			Labels:       spec.Labels,
			Tty:          spec.TTY,
			OpenStdin:    true,
			StdinOnce:    true,
			AttachStdin:  true,
			AttachStdout: true,
			AttachStderr: true,
		},
		HostConfig: &container.HostConfig{
			Mounts:      mounts,
			Runtime:     spec.Runtime,
			AutoRemove:  !spec.Keep,
			Init:        &init,
			ExtraHosts:  []string{"host.docker.internal:host-gateway"},
			ConsoleSize: [2]uint{spec.Rows, spec.Columns},
		},
	}

	if joined := cmp.Or(spec.Network, b.network); joined != "" {
		options.NetworkingConfig = &network.NetworkingConfig{
			EndpointsConfig: map[string]*network.EndpointSettings{joined: {}},
		}
	}

	created, err := b.docker.ContainerCreate(ctx, options)
	return created.ID, err
}

func (b *Box) Start(ctx context.Context, id string) error {
	_, err := b.docker.ContainerStart(ctx, id, client.ContainerStartOptions{})
	return err
}

func (b *Box) Stop(ctx context.Context, id string) error {
	_, err := b.docker.ContainerStop(ctx, id, client.ContainerStopOptions{})
	return err
}

func (b *Box) Remove(ctx context.Context, id string) error {
	_, err := b.docker.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
	return err
}

func (b *Box) Rename(ctx context.Context, id, name string) error {
	_, err := b.docker.ContainerRename(ctx, id, client.ContainerRenameOptions{NewName: name})
	return err
}

func (b *Box) Exists(ctx context.Context, id string) bool {
	_, err := b.docker.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	return err == nil
}

func (b *Box) Running(ctx context.Context, id string) bool {
	found, err := b.docker.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	return err == nil && found.Container.State != nil && found.Container.State.Running
}

func (b *Box) Commit(ctx context.Context, id, image string) error {
	_, err := b.docker.ContainerCommit(ctx, id, client.ContainerCommitOptions{Reference: image})
	return err
}

func (b *Box) Image(ctx context.Context, image string) (string, error) {
	if err := b.pull(ctx, image); err != nil {
		return "", err
	}

	found, err := b.docker.ImageInspect(ctx, image)
	return found.ID, err
}

func (b *Box) HasImage(ctx context.Context, image string) bool {
	_, err := b.docker.ImageInspect(ctx, image)
	return err == nil
}

func (b *Box) Forget(ctx context.Context, image string) {
	b.docker.ImageRemove(ctx, image, client.ImageRemoveOptions{Force: true})
}

func (b *Box) Take(ctx context.Context, id, path string) (io.ReadCloser, error) {
	copied, err := b.docker.CopyFromContainer(ctx, id, client.CopyFromContainerOptions{SourcePath: path})
	return copied.Content, err
}

func (b *Box) Labeled(ctx context.Context, label string) ([]string, error) {
	found, err := b.docker.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: make(client.Filters).Add("label", label)})
	if err != nil {
		return nil, err
	}

	ids := make([]string, len(found.Items))
	for i, item := range found.Items {
		ids[i] = item.ID
	}

	return ids, nil
}

func (b *Box) follow(stream client.HijackedResponse, spec Spec) *Process {
	process := &Process{box: b, Input: stream.Conn, stderr: &bytes.Buffer{}, done: make(chan struct{})}

	if spec.Input != "" {
		io.WriteString(stream.Conn, spec.Input)
		stream.CloseWrite()
	}

	if spec.TTY {
		process.Output = stream.Reader
		close(process.done)

		return process
	}

	output, writer := io.Pipe()
	process.Output = output

	go func() {
		_, err := stdcopy.StdCopy(writer, &tail{buffer: process.stderr}, stream.Reader)

		writer.CloseWithError(err)
		stream.Close()
		close(process.done)
	}()

	return process
}

func (b *Box) pull(ctx context.Context, image string) error {
	if _, err := b.docker.ImageInspect(ctx, image); err == nil {
		return nil
	}

	pulling, err := b.docker.ImagePull(ctx, image, client.ImagePullOptions{})
	if err != nil {
		return err
	}
	defer pulling.Close()

	return pulling.Wait(ctx)
}

func (p *Process) Wait(ctx context.Context) (int, string, error) {
	if p.exec != "" {
		return p.waitExec(ctx)
	}

	waiting := p.box.docker.ContainerWait(ctx, p.id, client.ContainerWaitOptions{Condition: container.WaitConditionNotRunning})

	select {
	case result := <-waiting.Result:
		<-p.done
		return int(result.StatusCode), p.stderr.String(), nil
	case err := <-waiting.Error:
		return -1, p.stderr.String(), err
	case <-ctx.Done():
		return -1, p.stderr.String(), ctx.Err()
	}
}

func (p *Process) waitExec(ctx context.Context) (int, string, error) {
	select {
	case <-p.done:
	case <-ctx.Done():
		return -1, p.stderr.String(), ctx.Err()
	}

	state, err := p.box.docker.ExecInspect(ctx, p.exec, client.ExecInspectOptions{})
	return state.ExitCode, p.stderr.String(), err
}

func (p *Process) Stop(ctx context.Context) error {
	if p.exec != "" {
		_, err := p.box.Do(ctx, p.id, Spec{User: p.user, Command: []string{"sh", "-c", `kill -TERM "$(cat "$0")"`, p.mark}})
		return err
	}

	_, err := p.box.docker.ContainerStop(ctx, p.id, client.ContainerStopOptions{Signal: "SIGTERM"})
	return err
}

func (p *Process) Resize(ctx context.Context, columns, rows uint) {
	p.box.docker.ContainerResize(ctx, p.id, client.ContainerResizeOptions{Width: columns, Height: rows})
}

func (p *Process) Close() {
	p.Input.Close()
}

type tail struct {
	buffer *bytes.Buffer
}

func (t *tail) Write(data []byte) (int, error) {
	t.buffer.Write(data)

	if extra := t.buffer.Len() - 8192; extra > 0 {
		t.buffer.Next(extra)
	}

	return len(data), nil
}
