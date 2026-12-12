// Package client talks to a macflock pool server.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/asrithtanniru/macflock/internal/api"
)

var ErrConflict = errors.New("lease lost")

type Client struct {
	Base  string
	Token string
	HTTP  *http.Client
}

func New(base, token string) *Client {
	return &Client{Base: strings.TrimRight(base, "/"), Token: token, HTTP: &http.Client{Timeout: 60 * time.Second}}
}

func (c *Client) do(method, path string, in, out any) error {
	return c.doCtx(context.Background(), method, path, in, out)
}

func (c *Client) doCtx(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("X-Pool-Token", c.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusConflict {
		return ErrConflict
	}
	if resp.StatusCode >= 300 {
		var e struct{ Detail string }
		json.NewDecoder(resp.Body).Decode(&e)
		if e.Detail == "" {
			e.Detail = resp.Status
		}
		return fmt.Errorf("server: %s", e.Detail)
	}
	if out == nil {
		io.Copy(io.Discard, resp.Body)
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *Client) Submit(j api.SubmitJob) (r api.SubmitResult, err error) {
	err = c.do("POST", "/jobs", j, &r)
	return
}

// Claim asks for work, waiting at the server up to wait for some to arrive.
func (c *Client) Claim(ctx context.Context, cl api.Claim, wait time.Duration) (r api.ClaimResult, err error) {
	path := "/claim"
	if wait > 0 {
		path += "?wait=" + strconv.Itoa(int(wait.Seconds()))
	}
	err = c.doCtx(ctx, "POST", path, cl, &r)
	return
}
func (c *Client) Heartbeat(id string, l api.Lease) error {
	return c.do("POST", "/subtasks/"+id+"/heartbeat", l, nil)
}
func (c *Client) Complete(id string, cm api.Complete) error {
	return c.do("POST", "/subtasks/"+id+"/complete", cm, nil)
}
func (c *Client) Fail(id string, f api.Fail) error {
	return c.do("POST", "/subtasks/"+id+"/fail", f, nil)
}
func (c *Client) Ping(p api.Ping) error { return c.do("POST", "/executors/ping", p, nil) }
func (c *Client) Job(id string) (s api.JobStatus, err error) {
	err = c.do("GET", "/jobs/"+id, nil, &s)
	return
}
func (c *Client) Stats() (s api.Stats, err error) {
	err = c.do("GET", "/stats", nil, &s)
	return
}

func (c *Client) Settings() (s api.Settings, err error) {
	err = c.do("GET", "/settings", nil, &s)
	return
}

// SetSettings changes the pool's defaults; the server accepts it only from
// the Mac that hosts the pool.
func (c *Client) SetSettings(v api.Settings) (s api.Settings, err error) {
	err = c.do("PUT", "/settings", v, &s)
	return
}

// Result streams a finished job's result body to w.
func (c *Client) Result(id string, w io.Writer) error {
	req, _ := http.NewRequest("GET", c.Base+"/jobs/"+id+"/result", nil)
	req.Header.Set("X-Pool-Token", c.Token)
	hc := *c.HTTP
	hc.Timeout = 0 // big results can take a while
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("server: %s", resp.Status)
	}
	_, err = io.Copy(w, resp.Body)
	return err
}
