package custom

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/azrila-com/zehin-ai/connectors"
	"github.com/azrila-com/zehin-ai/connectors/bridge"
)

var Start func(ctx context.Context, command, environment []string) (io.ReadCloser, io.WriteCloser, error)

func init() {
	connectors.Register(&connectors.Connector{
		Name:     "custom",
		Label:    "Custom MCP",
		About:    "An MCP server that you add by address or by command. Each of its tools asks before it runs.",
		Separate: true,
		Fields: []connectors.Field{
			{Name: "address", Label: "Address", Help: "The URL of a running MCP server. The Zehin AI server must reach it.", Optional: true},
			{Name: "headers", Label: "Headers", Help: "One on each line, for example Authorization: Bearer abc", Lines: true, Secret: true, Optional: true},
			{Name: "command", Label: "Command", Help: "The program that starts the MCP server on the Zehin AI server, for example npx", Optional: true},
			{Name: "arguments", Label: "Arguments", Help: "One on each line", Lines: true, Optional: true},
			{Name: "environment", Label: "Environment values", Help: "One on each line, for example API_KEY=abc", Lines: true, Secret: true, Optional: true},
		},
		Open: open,
	})
}

func open(ctx context.Context, account connectors.Account) (connectors.Session, error) {
	address, command := account.Settings["address"], account.Settings["command"]

	switch {
	case address != "" && command != "":
		return nil, errors.New("enter an address or a command, not both")

	case address != "":
		header := http.Header{}
		for _, line := range lines(account.Settings["headers"]) {
			name, value, _ := strings.Cut(line, ":")
			header.Set(strings.TrimSpace(name), strings.TrimSpace(value))
		}

		return bridge.HTTP(ctx, address, header, nil)

	case command != "":
		started := append([]string{command}, lines(account.Settings["arguments"])...)

		output, input, err := Start(ctx, started, lines(account.Settings["environment"]))
		if err != nil {
			return nil, err
		}

		return bridge.Stream(ctx, output, input, nil)
	}

	return nil, errors.New("enter the address of an MCP server or the command that starts one")
}

func lines(text string) []string {
	var entries []string

	for line := range strings.Lines(text) {
		if entry := strings.TrimSpace(line); entry != "" {
			entries = append(entries, entry)
		}
	}

	return entries
}
