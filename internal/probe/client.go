package probe

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kaze-kaze/media-exporter/internal/netutil"
)

type Client struct {
	HTTP      *http.Client
	IPVersion string
}

type Response struct {
	StatusCode int
	Body       []byte
	Header     http.Header
	FinalURL   string
}

func NewClient(ipVersion string, timeout time.Duration) *Client {
	return &Client{HTTP: netutil.NewHTTPClient(ipVersion, timeout), IPVersion: ipVersion}
}

func (c *Client) Get(ctx context.Context, target string, headers map[string]string) (Response, error) {
	return c.Do(ctx, http.MethodGet, target, nil, headers)
}

func (c *Client) PostJSON(ctx context.Context, target string, body string, headers map[string]string) (Response, error) {
	if headers == nil {
		headers = make(map[string]string)
	}
	if _, ok := headers["Content-Type"]; !ok {
		headers["Content-Type"] = "application/json"
	}
	return c.Do(ctx, http.MethodPost, target, strings.NewReader(body), headers)
}

func (c *Client) PostForm(ctx context.Context, target string, values url.Values, headers map[string]string) (Response, error) {
	if headers == nil {
		headers = make(map[string]string)
	}
	headers["Content-Type"] = "application/x-www-form-urlencoded"
	return c.Do(ctx, http.MethodPost, target, strings.NewReader(values.Encode()), headers)
}

func (c *Client) Do(ctx context.Context, method, target string, body io.Reader, headers map[string]string) (Response, error) {
	var requestBody io.Reader
	if body != nil {
		data, err := io.ReadAll(body)
		if err != nil {
			return Response{}, err
		}
		requestBody = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, requestBody)
	if err != nil {
		return Response{}, err
	}
	req.Header.Set("User-Agent", netutil.BrowserUserAgent)
	req.Header.Set("Accept", "*/*")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Response{}, err
	}
	defer resp.Body.Close()
	data, err := netutil.ReadBody(resp)
	if err != nil {
		return Response{}, err
	}
	finalURL := target
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return Response{
		StatusCode: resp.StatusCode,
		Body:       data,
		Header:     resp.Header.Clone(),
		FinalURL:   finalURL,
	}, nil
}
