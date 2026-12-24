package providers

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func fetch(ctx context.Context, url string) (io.ReadCloser, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}

	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("%s answered %s", url, response.Status)
	}

	return response.Body, nil
}

func fetchText(ctx context.Context, url string) (string, error) {
	body, err := fetch(ctx, url)
	if err != nil {
		return "", err
	}
	defer body.Close()

	text, err := io.ReadAll(io.LimitReader(body, 1<<20))
	return strings.TrimSpace(string(text)), err
}

func fetchJSON(ctx context.Context, url string, target any) error {
	body, err := fetch(ctx, url)
	if err != nil {
		return err
	}
	defer body.Close()

	return json.NewDecoder(body).Decode(target)
}

func saveBinary(ctx context.Context, url, sum, target string) error {
	body, err := fetch(ctx, url)
	if err != nil {
		return err
	}
	defer body.Close()

	return write(body, sum, target)
}

func unpack(ctx context.Context, url, sum, folder string) error {
	body, err := fetch(ctx, url)
	if err != nil {
		return err
	}
	defer body.Close()

	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}

	root, err := os.OpenRoot(folder)
	if err != nil {
		return err
	}
	defer root.Close()

	hash := sha256.New()

	unzipped, err := gzip.NewReader(io.TeeReader(body, hash))
	if err != nil {
		return err
	}

	archive := tar.NewReader(unzipped)
	for {
		entry, err := archive.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}

		if err := extract(root, entry, archive); err != nil {
			return err
		}
	}

	io.Copy(io.Discard, body)
	return check(hash.Sum(nil), sum)
}

func extract(root *os.Root, entry *tar.Header, content io.Reader) error {
	switch entry.Typeflag {
	case tar.TypeDir:
		return root.MkdirAll(entry.Name, 0o755)

	case tar.TypeSymlink:
		return root.Symlink(entry.Linkname, entry.Name)

	case tar.TypeReg:
		if err := root.MkdirAll(filepath.Dir(entry.Name), 0o755); err != nil {
			return err
		}

		file, err := root.OpenFile(entry.Name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, entry.FileInfo().Mode().Perm())
		if err != nil {
			return err
		}
		defer file.Close()

		_, err = io.Copy(file, content)
		return err
	}

	return nil
}

func write(content io.Reader, sum, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}

	file, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(file, hash), content); err != nil {
		return err
	}

	return check(hash.Sum(nil), sum)
}

func check(actual []byte, expected string) error {
	if expected == "" || hex.EncodeToString(actual) == strings.ToLower(expected) {
		return nil
	}

	return errors.New("the downloaded file does not match its published checksum")
}
