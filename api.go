package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type client struct {
	key  string
	http *http.Client
}

type domain struct {
	Name           string `json:"fulldomain"`
	DKIM           string `json:"dkim_selector"`
	DKIMTarget     string `json:"dkim_expected"`
	DKIMVerified   bool   `json:"dkim_verified"`
	Return         string `json:"rpath_selector"`
	ReturnTarget   string `json:"rpath_expected"`
	ReturnVerified bool   `json:"rpath_verified"`
}

func (d domain) verified() bool { return d.DKIMVerified && d.ReturnVerified }

type result struct {
	Domains []struct {
		Domain domain `json:"domain"`
	} `json:"domains"`
	Error string `json:"error"`
	Code  string `json:"error_code"`
}

func (c *client) post(ctx context.Context, op, name string) (*result, error) {
	params := map[string]any{}
	if name != "" {
		params["domain"] = name
	}
	if op == "add" {
		params["auto_verify"] = false
	}
	if op == "add" || op == "verify" {
		params["requisition_ssl"] = false
	}
	var data result
	if err := c.request(ctx, "domain/"+op, params, &data); err != nil {
		return nil, err
	}
	if data.Error != "" || data.Code != "" {
		return nil, fmt.Errorf("domain/%s rejected the request", op)
	}
	if op == "remove" && data.Domains == nil {
		return nil, errors.New("missing domains in remove response")
	}
	return &data, nil
}

func (c *client) request(ctx context.Context, op string, params map[string]any, out any) error {
	return c.do(ctx, http.MethodPost, op, params, out)
}

func (c *client) do(ctx context.Context, method, op string, params map[string]any, out any) error {
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://api.smtp2go.com/v3/"+op, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Smtp2go-Api-Key", c.key)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%s request failed", op)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned HTTP %d", op, resp.StatusCode)
	}
	// Key removal may return HTTP 200 without data. The caller verifies inventory.
	if out == nil {
		return nil
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	// Errors can echo caller input. Keep response bodies out of diagnostics.
	if json.NewDecoder(resp.Body).Decode(&envelope) != nil || len(envelope.Data) == 0 || string(envelope.Data) == "null" || json.Unmarshal(envelope.Data, out) != nil {
		return fmt.Errorf("%s returned an error or invalid response", op)
	}
	return nil
}

func (c *client) lookup(ctx context.Context, name string) (*domain, error) {
	// A filtered view can return HTTP 400 for a missing domain.
	r, err := c.post(ctx, "view", "")
	if err != nil {
		return nil, err
	}
	if r.Domains == nil {
		return nil, errors.New("missing domains in view response")
	}
	for _, entry := range r.Domains {
		d := entry.Domain
		if d.Name == "" {
			return nil, errors.New("missing domain name in view response")
		}
		if strings.EqualFold(d.Name, name) {
			if d.DKIM == "" || d.Return == "" || d.DKIMTarget == "" || d.ReturnTarget == "" {
				return nil, errors.New("missing DNS fields in view response")
			}
			return &d, nil
		}
	}
	return nil, nil
}

func (c *client) verify(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	for {
		if _, err := c.post(ctx, "verify", name); err != nil {
			return err
		}
		d, err := c.lookup(ctx, name)
		if err != nil {
			return err
		}
		if d == nil {
			return errors.New("sender domain does not exist")
		}
		if d.verified() {
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.New("verification stopped before DKIM and return path were confirmed")
		case <-time.After(30 * time.Second):
		}
	}
}
