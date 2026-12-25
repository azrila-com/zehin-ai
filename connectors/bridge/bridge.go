package bridge

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/azrila-com/zehin-ai/connectors"
)

type Session struct {
	client *mcp.ClientSession
	shape  Shape
}

type Shape func(tool *connectors.Tool) bool

type signed struct {
	header http.Header
}

func HTTP(ctx context.Context, address string, header http.Header, shape Shape) (*Session, error) {
	return open(ctx, &mcp.StreamableClientTransport{
		Endpoint:             address,
		HTTPClient:           &http.Client{Transport: signed{header: header}},
		DisableStandaloneSSE: true,
	}, shape)
}

func Stream(ctx context.Context, reader io.ReadCloser, writer io.WriteCloser, shape Shape) (*Session, error) {
	return open(ctx, &mcp.IOTransport{Reader: reader, Writer: writer}, shape)
}

func open(ctx context.Context, transport mcp.Transport, shape Shape) (*Session, error) {
	starting, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()

	client := mcp.NewClient(&mcp.Implementation{Name: "zehin", Title: "Zehin AI", Version: "1"}, nil)

	session, err := client.Connect(starting, transport, nil)
	if err != nil {
		return nil, err
	}

	return &Session{client: session, shape: shape}, nil
}

func (s *Session) Tools(ctx context.Context) ([]connectors.Tool, error) {
	var tools []connectors.Tool

	for remote, err := range s.client.Tools(ctx, nil) {
		if err != nil {
			return nil, err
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

	return http.DefaultTransport.RoundTrip(request)
}
