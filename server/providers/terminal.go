package providers

import (
	"context"
	"net/http"
	"os"
	"strconv"

	"github.com/coder/websocket"

	"github.com/azrila-com/zehin-ai/server/box"
)

func (a *API) terminal(w http.ResponseWriter, r *http.Request) {
	cli, known := clis[r.PathValue("name")]
	if !known {
		http.NotFound(w, r)
		return
	}

	spec, err := a.signInSpec(r.Context(), cli, cli.signIn)
	if err != nil {
		http.Error(w, "Install "+cli.Label+" before you sign in.", http.StatusConflict)
		return
	}

	columns, _ := strconv.ParseUint(r.URL.Query().Get("cols"), 10, 16)
	rows, _ := strconv.ParseUint(r.URL.Query().Get("rows"), 10, 16)
	spec.TTY, spec.Columns, spec.Rows = true, uint(columns), uint(rows)

	socket, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer socket.CloseNow()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	process, err := a.box.Run(ctx, spec)
	if err != nil {
		socket.Close(websocket.StatusInternalError, "The server could not start the sign-in.")
		return
	}
	defer process.Stop(context.Background())

	go func() {
		defer cancel()

		for {
			_, typed, err := socket.Read(ctx)
			if err != nil {
				process.Stop(context.Background())
				return
			}

			process.Input.Write(typed)
		}
	}()

	shown := make([]byte, 32*1024)
	for {
		size, err := process.Output.Read(shown)
		if size > 0 && socket.Write(ctx, websocket.MessageBinary, shown[:size]) != nil {
			break
		}
		if err != nil {
			break
		}
	}

	if cli.hasSignIn(a.Home(cli.Name)) {
		a.signedIn(context.Background(), cli)
	}

	socket.Close(websocket.StatusNormalClosure, "")
}

func (a *API) revoke(ctx context.Context, cli *cli) {
	if cli.signOut == nil || !cli.hasSignIn(a.Home(cli.Name)) {
		return
	}

	spec, err := a.signInSpec(ctx, cli, cli.signOut)
	if err != nil {
		return
	}

	if process, err := a.box.Run(ctx, spec); err == nil {
		process.Wait(ctx)
	}
}

func (a *API) signInSpec(ctx context.Context, cli *cli, args []string) (box.Spec, error) {
	row, err := a.queries.Provider(ctx, cli.Name)
	if err != nil {
		return box.Spec{}, err
	}
	if row.Version == nil {
		return box.Spec{}, ErrNotReady
	}

	home := a.Home(cli.Name)
	if err := os.MkdirAll(home, 0o755); err != nil {
		return box.Spec{}, err
	}
	os.Chown(home, 1000, 1000)

	return box.Spec{
		Image:   a.image,
		Command: append([]string{Folder + "/" + cli.binary}, args...),
		Env:     []string{"TERM=xterm-256color", "HOME=" + signInFolder, cli.home + "=" + signInFolder, "DISABLE_UPDATES=1"},
		Dir:     signInFolder,
		User:    runUser,
		Mounts: []box.Mount{
			{Source: a.version(cli.Name, *row.Version), Target: Folder, ReadOnly: true},
			{Source: home, Target: signInFolder},
		},
	}, nil
}
