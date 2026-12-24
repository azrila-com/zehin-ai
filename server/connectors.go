package main

import (
	"context"
	"io"

	"github.com/azrila-com/zehin-ai/connectors/custom"
	_ "github.com/azrila-com/zehin-ai/connectors/github"
	_ "github.com/azrila-com/zehin-ai/connectors/jira"
	_ "github.com/azrila-com/zehin-ai/connectors/linear"
	_ "github.com/azrila-com/zehin-ai/connectors/sentry"
	"github.com/azrila-com/zehin-ai/server/box"
)

type stdio struct {
	io.Reader
	process *box.Process
}

func (s stdio) Close() error {
	return s.process.Stop(context.Background())
}

func startCommands(containers *box.Box, image string) {
	custom.Start = func(ctx context.Context, command, environment []string) (io.ReadCloser, io.WriteCloser, error) {
		process, err := containers.Run(context.WithoutCancel(ctx), box.Spec{
			Image:   image,
			Command: command,
			Env:     environment,
			Labels:  map[string]string{"zehin.connector": "custom"},
		})
		if err != nil {
			return nil, nil, err
		}

		return stdio{Reader: process.Output, process: process}, process.Input, nil
	}
}
