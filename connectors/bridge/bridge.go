package bridge

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/azrila-com/zehin-ai/connectors"
)

const patience = 30 * time.Second

type Session struct {
	client *mcp.ClientSession
	shape  Shape
	status *atomic.Int32
}

type Shape func(tool *connectors.Tool) bool

type signed struct {
	header http.Header
	status *atomic.Int32
}

func HTTP(ctx context.Context, address string, header http.Header, shape Shape) (*Session, error) {
	status := &atomic.Int32{}

	return open(ctx, &mcp.StreamableClientTransport{
		Endpoint:             address,
		HTTPClient:           &http.Client{Transport: signed{header: header, status: status}},
		DisableStandaloneSSE: true,
	}, shape, status)
}

func Stream(ctx context.Context, reader io.ReadCloser, writer io.WriteCloser, shape Shape) (*Session, error) {
	return open(ctx, &mcp.IOTransport{Reader: reader, Writer: writer}, shape, &atomic.Int32{})
}

func open(ctx context.Context, transport mcp.Transport, shape Shape, status *atomic.Int32) (*Session, error) {
	starting, cancel := context.WithTimeout(context.WithoutCancel(ctx), patience)
	defer cancel()

	client := mcp.NewClient(&mcp.Implementation{Name: "zehin", Title: "Zehin AI", Version: "1"}, nil)

	session, err := client.Connect(starting, transport, nil)
	if err != nil {
		return nil, explain(err, status)
	}

	return &Session{client: session, shape: shape, status: status}, nil
}

func (s *Session) Tools(ctx context.Context) ([]connectors.Tool, error) {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()

	var tools []connectors.Tool

	for remote, err := range s.client.Tools(ctx, nil) {
		if err != nil {
			return nil, explain(err, s.status)
		}

		schema, _ := json.Marshal(remote.InputSchema)
		tool := connectors.Tool{Name: remote.Name, Title: remote.Title, Description: remote.Description, Schema: schema}

		if remote.Annotations != nil {
			tool.Title = cmp.Or(tool.Title, remote.Annotations.Title)
		}
		if s.shape == nil || s.shape(&tool) {
			tools = append(tools, tool)
		}
	}

	return tools, nil
}

func (s *Session) Call(ctx context.Context, tool string, inputs json.RawMessage) (connectors.Result, error) {
	answer, err := s.client.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: inputs})
	if err != nil {
		return connectors.Result{}, err
	}

	result := connectors.Result{Failed: answer.IsError}
	var text []string

	for _, part := range answer.Content {
		switch part := part.(type) {
		case *mcp.TextContent:
			text = append(text, part.Text)
		case *mcp.ImageContent:
			result.Images = append(result.Images, connectors.Image{Data: part.Data, MediaType: part.MIMEType})
		}
	}

	result.Text = strings.Join(text, "\n")
	return result, nil
}

func (s *Session) Close() error {
	return s.client.Close()
}

func (s signed) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	for name, values := range s.header {
		if request.Header.Get(name) == "" {
			request.Header[name] = values
		}
	}

	response, err := http.DefaultTransport.RoundTrip(request)
	if err == nil && request.Method == http.MethodPost {
		s.status.Store(int32(response.StatusCode))
	}

	return response, err
}

func explain(err error, status *atomic.Int32) error {
	var unreachable *url.Error

	switch answered := int(status.Load()); {
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("the server did not answer in %d seconds", int(patience.Seconds()))

	case errors.As(err, &unreachable):
		return fmt.Errorf("the request did not reach the server: %w", unreachable.Err)

	case answered == http.StatusUnauthorized || answered == http.StatusForbidden:
		return fmt.Errorf("the server refused the sign-in (%d %s)", answered, http.StatusText(answered))
	}

	return err
}
