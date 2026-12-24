package core

import (
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/azrila-com/zehin-ai/server/db"
	"github.com/azrila-com/zehin-ai/server/providers"
)

var registries = strings.Fields(`
	registry.npmjs.org registry.yarnpkg.com nodejs.org
	pypi.org files.pythonhosted.org
	rubygems.org index.rubygems.org
	crates.io static.crates.io index.crates.io static.rust-lang.org sh.rustup.rs
	proxy.golang.org sum.golang.org go.dev dl.google.com
	repo.maven.apache.org repo1.maven.org plugins.gradle.org services.gradle.org downloads.gradle.org
	packagist.org repo.packagist.org getcomposer.org
	archive.ubuntu.com security.ubuntu.com ports.ubuntu.com ppa.launchpadcontent.net deb.debian.org
	registry-1.docker.io auth.docker.io production.cloudflare.docker.com ghcr.io pkg-containers.githubusercontent.com
	github.com codeload.github.com objects.githubusercontent.com raw.githubusercontent.com release-assets.githubusercontent.com
	cdn.playwright.dev playwright.download.prss.microsoft.com
`)

func (c *Core) egress(w http.ResponseWriter, r *http.Request) {
	project, known := c.traveller(r)
	if !known {
		w.Header().Set("Proxy-Authenticate", `Basic realm="Zehin AI"`)
		http.Error(w, "This proxy serves thread environments only.", http.StatusProxyAuthRequired)
		return
	}

	host := r.URL.Hostname()
	if r.Method == http.MethodConnect {
		host, _, _ = net.SplitHostPort(r.Host)
	}

	if !permitted(project, host) {
		http.Error(w, "Zehin AI blocks "+host+". The network access of this project does not include it. The owner can add the domain in project Settings, Environment.", http.StatusForbidden)
		return
	}

	if r.Method == http.MethodConnect {
		tunnel(w, r)
		return
	}

	forward(w, r)
}

func (c *Core) traveller(r *http.Request) (db.Project, bool) {
	encoded, basic := strings.CutPrefix(r.Header.Get("Proxy-Authorization"), "Basic ")
	login, err := base64.StdEncoding.DecodeString(encoded)
	_, secret, _ := strings.Cut(string(login), ":")

	if !basic || err != nil || secret == "" {
		return db.Project{}, false
	}

	if thread, err := c.queries.ThreadBySecret(r.Context(), secret); err == nil {
		project, err := c.queries.Project(r.Context(), thread.ProjectID)
		return project, err == nil
	}

	projects, err := c.queries.Projects(r.Context())
	if err != nil {
		return db.Project{}, false
	}

	for _, project := range projects {
		if c.setupSecret(project.ID) == secret {
			return project, true
		}
	}

	return db.Project{}, false
}

func permitted(project db.Project, host string) bool {
	host = strings.ToLower(host)
	allowed := providers.Domains()

	if project.Network != "none" {
		allowed = slices.Concat(allowed, registries, project.Domains)
	}

	return slices.ContainsFunc(allowed, func(domain string) bool {
		domain = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(domain), "*."))
		return domain != "" && (host == domain || strings.HasSuffix(host, "."+domain))
	})
}

func tunnel(w http.ResponseWriter, r *http.Request) {
	dialer := net.Dialer{Timeout: 15 * time.Second}

	upstream, err := dialer.DialContext(r.Context(), "tcp", r.Host)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer upstream.Close()

	client, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer client.Close()

	client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))

	go func() {
		io.Copy(upstream, buffered)
		upstream.Close()
	}()
	io.Copy(client, upstream)
}

func forward(w http.ResponseWriter, r *http.Request) {
	sent := r.Clone(r.Context())
	sent.RequestURI = ""
	sent.Header.Del("Proxy-Authorization")
	sent.Header.Del("Proxy-Connection")

	response, err := http.DefaultTransport.RoundTrip(sent)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer response.Body.Close()

	for name, values := range response.Header {
		w.Header()[name] = values
	}

	w.WriteHeader(response.StatusCode)
	io.Copy(w, response.Body)
}
