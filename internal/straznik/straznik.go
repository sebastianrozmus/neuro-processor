// Package straznik talks to the price guard (tools/straznik/serve.py): a
// check of every keeper's line by the rules of the tests of the talking
// model, run on the CPU beside the game, whatever model wrote the line.
package straznik

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/sebastianrozmus/neuro-processor/internal/game"
)

// timeout bounds one question to the guard: a slow guard must not hold up
// the talk, and a line it did not check is let through.
const timeout = 8 * time.Second

// Client is the guard behind a URL ("http://127.0.0.1:7791").
type Client struct {
	URL   string
	Tries int
	HTTP  *http.Client
}

// New is a client of the guard at url that rewrites a faulted line up to
// tries times before repairing the best one.
func New(url string, tries int) *Client {
	return &Client{URL: strings.TrimRight(url, "/"), Tries: max(tries, 0), HTTP: &http.Client{Timeout: timeout}}
}

// Rerolls is how many times a faulted line is written anew.
func (c *Client) Rerolls() int {
	return c.Tries
}

// Guard asks the guard about a line.
func (c *Client) Guard(ctx context.Context, turn game.GuardTurn) (game.GuardVerdict, error) {
	body, err := json.Marshal(turn)
	if err != nil {
		return game.GuardVerdict{}, err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/straznik", bytes.NewReader(body))
	if err != nil {
		return game.GuardVerdict{}, err
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := c.HTTP.Do(request)
	if err != nil {
		return game.GuardVerdict{}, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return game.GuardVerdict{}, fmt.Errorf("strażnik cen: %s", response.Status)
	}

	var verdict game.GuardVerdict
	if err := json.NewDecoder(response.Body).Decode(&verdict); err != nil {
		return game.GuardVerdict{}, err
	}

	return verdict, nil
}
