package core

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/azrila-com/zehin-ai/connectors"
	"github.com/azrila-com/zehin-ai/server/db"
)

const toolsAge = 5 * time.Minute

var humps = regexp.MustCompile(`([a-z0-9])([A-Z])`)

type Connector struct {
	Name     string             `json:"name"`
	Label    string             `json:"label"`
	About    string             `json:"about"`
	Fields   []connectors.Field `json:"fields" nullable:"false"`
	Resource *string            `json:"resource" doc:"Plural name of the resource type, for example Repositories. Null when the connector declares none."`
	Events   *Events            `json:"events"`
	Separate bool               `json:"separate" doc:"True when each account is a different server with its own tools"`
}

type Events struct {
	_ struct{} `nullable:"true"`

	Help  string `json:"help" doc:"Where the owner registers the webhook in the service"`
	Given bool   `json:"given" doc:"True when the service gives the secret and the owner enters it here"`
}

type Account struct {
	ID        uuid.UUID         `json:"id"`
	Connector string            `json:"connector"`
	Name      string            `json:"name"`
	Settings  map[string]string `json:"settings" doc:"The values that are not secret"`
	Webhook   *Webhook          `json:"webhook"`
	At        time.Time         `json:"at"`
}

type Webhook struct {
	_ struct{} `nullable:"true"`

	Address   string     `json:"address"`
	Secret    string     `json:"secret" doc:"The secret to enter in the service. Empty when the service gives the secret."`
	Delivered *time.Time `json:"delivered" doc:"Time of the last delivery that the server accepted"`
}

type AccountTool struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Read  bool   `json:"read" doc:"True for a tool that changes nothing. A write tool asks the owner."`
}

type Selected struct {
	Account  uuid.UUID `json:"account"`
	Resource string    `json:"resource"`
	Label    string    `json:"label"`
}

type Connections struct {
	Accounts  []uuid.UUID `json:"accounts" nullable:"false" doc:"Saved accounts that this project uses"`
	Resources []Selected  `json:"resources" nullable:"false"`
}

type connectorsOutput struct {
	Body []Connector `nullable:"false"`
}

type accountsOutput struct {
	Body []Account `nullable:"false"`
}

type accountOutput struct {
	Body Account
}

type accountToolsOutput struct {
	Body []AccountTool `nullable:"false"`
}

type connectionsOutput struct {
	Body Connections
}

type itemsOutput struct {
	Body []connectors.Item `nullable:"false"`
}

type saveAccountInput struct {
	Body struct {
		Connector string            `json:"connector"`
		Name      string            `json:"name" minLength:"1" maxLength:"80"`
		Settings  map[string]string `json:"settings"`
	}
}

type accountID struct {
	Account uuid.UUID `path:"account"`
}

type accountSecretInput struct {
	Account uuid.UUID `path:"account"`
	Body    struct {
		Value string `json:"value" minLength:"1" maxLength:"512"`
	}
}

type projectAccount struct {
	Project uuid.UUID `path:"project"`
	Account uuid.UUID `path:"account"`
}

type availableInput struct {
	Project uuid.UUID `path:"project"`
	Account uuid.UUID `path:"account"`
	Search  string    `query:"search"`
}

type selectResourceInput struct {
	Project uuid.UUID `path:"project"`
	Body    Selected
}

type unselectResourceInput struct {
	Project  uuid.UUID `path:"project"`
	Account  uuid.UUID `query:"account"`
	Resource string    `query:"resource"`
}

type link struct {
	session connectors.Session
	tools   []connectors.Tool
	at      time.Time
}

type links struct {
	mu   sync.Mutex
	open map[uuid.UUID]*link
}

func (c *Core) registerConnections(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-connectors",
		Method:      http.MethodGet,
		Path:        "/api/connectors",
		Summary:     "List the connectors of the MCP Directory",
	}, c.listConnectors)

	huma.Register(api, huma.Operation{
		OperationID: "list-accounts",
		Method:      http.MethodGet,
		Path:        "/api/accounts",
		Summary:     "List the saved connector accounts",
	}, c.listAccounts)

	huma.Register(api, huma.Operation{
		OperationID: "save-account",
		Method:      http.MethodPost,
		Path:        "/api/accounts",
		Summary:     "Connect an account. The server checks the connection before it saves the account.",
	}, c.saveAccount)

	huma.Register(api, huma.Operation{
		OperationID:   "remove-account",
		Method:        http.MethodDelete,
		Path:          "/api/accounts/{account}",
		Summary:       "Remove a saved account from the server and from every project",
		DefaultStatus: http.StatusNoContent,
	}, c.removeAccount)

	huma.Register(api, huma.Operation{
		OperationID:   "set-account-secret",
		Method:        http.MethodPut,
		Path:          "/api/accounts/{account}/secret",
		Summary:       "Save the webhook secret that the service gave",
		DefaultStatus: http.StatusNoContent,
	}, c.setAccountSecret)

	huma.Register(api, huma.Operation{
		OperationID: "list-account-tools",
		Method:      http.MethodGet,
		Path:        "/api/accounts/{account}/tools",
		Summary:     "List the tools of an account with their read or write label",
	}, c.listAccountTools)

	huma.Register(api, huma.Operation{
		OperationID: "get-connections",
		Method:      http.MethodGet,
		Path:        "/api/projects/{project}/connections",
		Summary:     "Get the accounts and resources that a project uses",
	}, c.getConnections)

	huma.Register(api, huma.Operation{
		OperationID:   "select-account",
		Method:        http.MethodPut,
		Path:          "/api/projects/{project}/accounts/{account}",
		Summary:       "Let a project use a saved account",
		DefaultStatus: http.StatusNoContent,
	}, c.selectAccount)

	huma.Register(api, huma.Operation{
		OperationID:   "unselect-account",
		Method:        http.MethodDelete,
		Path:          "/api/projects/{project}/accounts/{account}",
		Summary:       "Stop the use of a saved account in a project",
		DefaultStatus: http.StatusNoContent,
	}, c.unselectAccount)

	huma.Register(api, huma.Operation{
		OperationID: "list-available-resources",
		Method:      http.MethodGet,
		Path:        "/api/projects/{project}/accounts/{account}/resources",
		Summary:     "List the resources that an account can reach",
	}, c.listAvailable)

	huma.Register(api, huma.Operation{
		OperationID:   "select-resource",
		Method:        http.MethodPut,
		Path:          "/api/projects/{project}/resources",
		Summary:       "Let a project use one resource of an account",
		DefaultStatus: http.StatusNoContent,
	}, c.selectResource)

	huma.Register(api, huma.Operation{
		OperationID:   "unselect-resource",
		Method:        http.MethodDelete,
		Path:          "/api/projects/{project}/resources",
		Summary:       "Stop the use of one resource in a project",
		DefaultStatus: http.StatusNoContent,
	}, c.unselectResource)
}

func (c *Core) listConnectors(context.Context, *struct{}) (*connectorsOutput, error) {
	directory := []Connector{}

	for _, connector := range connectors.All() {
		entry := Connector{
			Name:     connector.Name,
			Label:    connector.Label,
			About:    connector.About,
			Fields:   append([]connectors.Field{}, connector.Fields...),
			Separate: connector.Separate,
		}

		if connector.Resource != nil {
			entry.Resource = &connector.Resource.Label
		}
		if connector.Events != nil {
			entry.Events = &Events{Help: connector.Events.Help, Given: connector.Events.Given}
		}

		directory = append(directory, entry)
	}

	return &connectorsOutput{Body: directory}, nil
}

func (c *Core) listAccounts(ctx context.Context, _ *struct{}) (*accountsOutput, error) {
	rows, err := c.queries.Accounts(ctx)
	if err != nil {
		return nil, err
	}

	accounts := make([]Account, len(rows))
	for i, row := range rows {
		accounts[i] = c.presentAccount(row)
	}

	return &accountsOutput{Body: accounts}, nil
}

func (c *Core) saveAccount(ctx context.Context, in *saveAccountInput) (*accountOutput, error) {
	connector, known := connectors.Find(in.Body.Connector)
	if !known {
		return nil, huma.Error422UnprocessableEntity("Zehin AI does not have this connector.")
	}

	settings := map[string]string{}
	for _, field := range connector.Fields {
		value := strings.TrimSpace(in.Body.Settings[field.Name])
		if value == "" && !field.Optional {
			return nil, huma.Error422UnprocessableEntity("Enter a value for " + field.Label + ".")
		}

		settings[field.Name] = value
	}

	account := connectors.Account{ID: uuid.New(), Name: strings.TrimSpace(in.Body.Name), Settings: settings}

	session, err := connector.Open(ctx, account)
	if err == nil {
		_, err = session.Tools(ctx)
		session.Close()
	}
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(failure(connector.Label, err))
	}

	identity := ""
	if connector.Identify != nil {
		identity, _ = connector.Identify(ctx, account)
	}

	encoded, _ := json.Marshal(settings)

	row, err := c.queries.CreateAccount(ctx, db.CreateAccountParams{
		Connector: connector.Name,
		Name:      account.Name,
		Settings:  encoded,
		Secret:    newToken(),
		Identity:  identity,
	})
	if err != nil {
		return nil, err
	}

	c.events.Changed("/api/accounts")
	return &accountOutput{Body: c.presentAccount(row)}, nil
}

func (c *Core) removeAccount(ctx context.Context, in *accountID) (*struct{}, error) {
	row, err := c.queries.Account(ctx, in.Account)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, huma.Error404NotFound("This account does not exist.")
	}
	if err != nil {
		return nil, err
	}

	projects, err := c.queries.AccountProjects(ctx, row.ID)
	if err != nil {
		return nil, err
	}

	if _, err := c.queries.DeleteAccount(ctx, row.ID); err != nil {
		return nil, err
	}

	c.disconnect(row.ID)

	for _, project := range projects {
		c.forget(ctx, project, row)
		c.leave(ctx, conversation{project: project}, "The owner removed the "+labelOf(row.Connector)+" account "+row.Name+" from the server. Work that needs it must wait. When work needs it, ask the owner to connect an account again.")
		c.events.Changed(path(project, ""))
	}

	c.events.Changed("/api/accounts")
	return nil, nil
}

func (c *Core) setAccountSecret(ctx context.Context, in *accountSecretInput) (*struct{}, error) {
	saved, err := c.queries.SetAccountSecret(ctx, db.SetAccountSecretParams{ID: in.Account, Secret: strings.TrimSpace(in.Body.Value)})
	if err != nil {
		return nil, err
	}
	if saved == 0 {
		return nil, huma.Error404NotFound("This account does not exist.")
	}

	c.events.Changed("/api/accounts")
	return nil, nil
}

func (c *Core) listAccountTools(ctx context.Context, in *accountID) (*accountToolsOutput, error) {
	row, err := c.queries.Account(ctx, in.Account)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, huma.Error404NotFound("This account does not exist.")
	}
	if err != nil {
		return nil, err
	}

	_, offered, err := c.connect(ctx, row)
	if err != nil {
		return nil, huma.Error502BadGateway(failure(labelOf(row.Connector), err))
	}

	tools := make([]AccountTool, len(offered))
	for i, tool := range offered {
		tools[i] = AccountTool{Name: tool.Name, Title: titleOf(tool), Read: tool.Read}
	}

	return &accountToolsOutput{Body: tools}, nil
}

func (c *Core) getConnections(ctx context.Context, in *projectID) (*connectionsOutput, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}

	accounts, err := c.queries.ProjectAccounts(ctx, in.Project)
	if err != nil {
		return nil, err
	}

	resources, err := c.queries.ProjectResources(ctx, in.Project)
	if err != nil {
		return nil, err
	}

	connections := Connections{Accounts: make([]uuid.UUID, len(accounts)), Resources: make([]Selected, len(resources))}
	for i, account := range accounts {
		connections.Accounts[i] = account.ID
	}
	for i, resource := range resources {
		connections.Resources[i] = Selected{Account: resource.AccountID, Resource: resource.Resource, Label: resource.Label}
	}

	return &connectionsOutput{Body: connections}, nil
}

func (c *Core) selectAccount(ctx context.Context, in *projectAccount) (*struct{}, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}
	if _, err := c.queries.Account(ctx, in.Account); err != nil {
		return nil, huma.Error404NotFound("This account does not exist.")
	}

	if err := c.queries.SelectAccount(ctx, db.SelectAccountParams{ProjectID: in.Project, AccountID: in.Account}); err != nil {
		return nil, err
	}

	c.events.Changed(path(in.Project, ""))
	return nil, nil
}

func (c *Core) unselectAccount(ctx context.Context, in *projectAccount) (*struct{}, error) {
	row, err := c.queries.Account(ctx, in.Account)
	if err != nil {
		return nil, huma.Error404NotFound("This account does not exist.")
	}

	if err := c.queries.UnselectAccount(ctx, db.UnselectAccountParams{ProjectID: in.Project, AccountID: in.Account}); err != nil {
		return nil, err
	}

	c.forget(ctx, in.Project, row)
	c.events.Changed(path(in.Project, ""))

	return nil, nil
}

func (c *Core) listAvailable(ctx context.Context, in *availableInput) (*itemsOutput, error) {
	row, err := c.queries.Account(ctx, in.Account)
	if err != nil {
		return nil, huma.Error404NotFound("This account does not exist.")
	}

	connector, known := connectors.Find(row.Connector)
	if !known || connector.Resource == nil {
		return &itemsOutput{Body: []connectors.Item{}}, nil
	}

	items, err := connector.Resource.List(ctx, accountOf(row), in.Search)
	if err != nil {
		return nil, huma.Error502BadGateway("Zehin AI could not read the list from " + connector.Label + ": " + err.Error())
	}

	return &itemsOutput{Body: append([]connectors.Item{}, items...)}, nil
}

func (c *Core) selectResource(ctx context.Context, in *selectResourceInput) (*struct{}, error) {
	if _, err := c.project(ctx, in.Project); err != nil {
		return nil, err
	}

	return nil, c.connectResource(ctx, in.Project, in.Body)
}

func (c *Core) unselectResource(ctx context.Context, in *unselectResourceInput) (*struct{}, error) {
	err := c.queries.UnselectResource(ctx, db.UnselectResourceParams{ProjectID: in.Project, AccountID: in.Account, Resource: in.Resource})
	if err != nil {
		return nil, err
	}

	c.events.Changed(path(in.Project, ""))
	return nil, nil
}

func (c *Core) forget(ctx context.Context, project uuid.UUID, account db.Account) {
	c.queries.UnselectAccountResources(ctx, db.UnselectAccountResourcesParams{ProjectID: project, AccountID: account.ID})

	connector, known := connectors.Find(account.Connector)
	if !known {
		return
	}

	left, _ := c.selected(ctx, project, connector, nil)
	if connector.Separate || len(left) == 0 {
		c.queries.ClearAllowlist(ctx, db.ClearAllowlistParams{ProjectID: project, Connector: keyOf(connector, account.ID)})
	}
}

func (c *Core) selected(ctx context.Context, project uuid.UUID, connector *connectors.Connector, only *uuid.UUID) ([]db.Account, error) {
	rows, err := c.queries.ProjectAccounts(ctx, project)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(rows, func(row db.Account) bool {
		return row.Connector != connector.Name || (only != nil && row.ID != *only)
	}), nil
}

func (c *Core) connect(ctx context.Context, row db.Account) (connectors.Session, []connectors.Tool, error) {
	connector, known := connectors.Find(row.Connector)
	if !known {
		return nil, nil, errors.New("this server does not have the connector " + row.Connector)
	}

	c.links.mu.Lock()
	defer c.links.mu.Unlock()

	if c.links.open == nil {
		c.links.open = map[uuid.UUID]*link{}
	}

	current := c.links.open[row.ID]
	if current == nil {
		session, err := connector.Open(ctx, accountOf(row))
		if err != nil {
			return nil, nil, err
		}

		current = &link{session: session}
		c.links.open[row.ID] = current
	}

	if time.Since(current.at) > toolsAge {
		tools, err := current.session.Tools(ctx)
		if err != nil {
			current.session.Close()
			delete(c.links.open, row.ID)

			return nil, nil, err
		}

		current.tools, current.at = tools, time.Now()
	}

	return current.session, current.tools, nil
}

func (c *Core) disconnect(account uuid.UUID) {
	c.links.mu.Lock()
	defer c.links.mu.Unlock()

	if current := c.links.open[account]; current != nil {
		current.session.Close()
		delete(c.links.open, account)
	}
}

func (c *Core) presentAccount(row db.Account) Account {
	account := Account{ID: row.ID, Connector: row.Connector, Name: row.Name, Settings: map[string]string{}, At: row.CreatedAt}

	connector, known := connectors.Find(row.Connector)
	if !known {
		return account
	}

	if connector.Events != nil {
		account.Webhook = &Webhook{
			Address:   strings.TrimSuffix(c.config.URL, "/") + "/hooks/" + row.ID.String(),
			Delivered: row.DeliveredAt,
		}

		if !connector.Events.Given {
			account.Webhook.Secret = row.Secret
		}
	}

	settings := accountOf(row).Settings
	for _, field := range connector.Fields {
		if !field.Secret {
			account.Settings[field.Name] = settings[field.Name]
		}
	}

	return account
}

func accountOf(row db.Account) connectors.Account {
	account := connectors.Account{ID: row.ID, Name: row.Name, Settings: map[string]string{}}
	json.Unmarshal(row.Settings, &account.Settings)

	return account
}

func keyOf(connector *connectors.Connector, account uuid.UUID) string {
	if connector.Separate {
		return account.String()
	}

	return connector.Name
}

func labelOf(name string) string {
	if connector, known := connectors.Find(name); known {
		return connector.Label
	}

	return name
}

func failure(label string, err error) string {
	reason := shorten(firstLine(err.Error()), 300)
	if !strings.HasSuffix(reason, "…") {
		reason = strings.TrimRight(reason, ".") + "."
	}

	return "Zehin AI could not connect to " + label + ": " + reason
}

func titleOf(tool connectors.Tool) string {
	if tool.Title != "" {
		return tool.Title
	}

	words := strings.ToLower(humps.ReplaceAllString(strings.ReplaceAll(tool.Name, "_", " "), "$1 $2"))
	return strings.ToUpper(words[:1]) + words[1:]
}
