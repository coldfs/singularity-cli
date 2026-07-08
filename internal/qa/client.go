// Package qa — клиент QA-panel (управление Тестовыми серверами).
// Сессионный токен протухает; do() при 401 делает один релогин по
// сохранённым кредам и один повтор запроса (ADR-0003).
package qa

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	baseURL    string
	username   string
	password   string
	token      string
	httpClient *http.Client
	onToken    func(token string)
}

func NewClient(baseURL, username, password, token string, onToken func(string)) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		username:   username,
		password:   password,
		token:      token,
		httpClient: &http.Client{Timeout: 30 * time.Second},
		onToken:    onToken,
	}
}

type ServerStatus struct {
	ID            int    `json:"id"`
	Status        string `json:"status"`
	Configuration struct {
		PlatformStatus string `json:"platformStatus"`
	} `json:"configuration"`
}

func (c *Client) Login() error {
	body, _ := json.Marshal(map[string]string{"username": c.username, "password": c.password})
	resp, err := c.httpClient.Post(c.baseURL+"/session/login", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("логин в QA-panel не удался: HTTP %d", resp.StatusCode)
	}
	var data struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return fmt.Errorf("логин в QA-panel: некорректный ответ: %w", err)
	}
	c.token = data.Token
	if c.onToken != nil {
		c.onToken(c.token)
	}
	return nil
}

func (c *Client) doOnce(method, path string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.baseURL+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.httpClient.Do(req)
}

// do выполняет запрос; при 401 — один авто-релогин и один повтор.
func (c *Client) do(method, path string, body any) ([]byte, error) {
	resp, err := c.doOnce(method, path, body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if err := c.Login(); err != nil {
			return nil, fmt.Errorf("сессия QA-panel протухла, релогин не удался: %w", err)
		}
		resp, err = c.doOnce(method, path, body)
		if err != nil {
			return nil, err
		}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("QA-panel %s %s: HTTP %d", method, path, resp.StatusCode)
	}
	return data, nil
}

func (c *Client) ServerStatus(name string) (*ServerStatus, error) {
	data, err := c.do(http.MethodGet, "/server/"+name, nil)
	if err != nil {
		return nil, err
	}
	var st ServerStatus
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("статус сервера %s: некорректный ответ: %w", name, err)
	}
	return &st, nil
}

func (c *Client) Start(name string) error {
	_, err := c.do(http.MethodPost, "/server/"+name+"/change-state",
		map[string]any{"state": "start", "lockMinutes": 240})
	return err
}

func (c *Client) Stop(name string) error {
	_, err := c.do(http.MethodPost, "/server/"+name+"/change-state",
		map[string]any{"state": "stop"})
	return err
}

func (c *Client) Recreate(serverID int) error {
	_, err := c.do(http.MethodPost, "/server-control/recreate",
		map[string]any{"serverId": serverID, "saveDb": false, "reason": []string{}})
	return err
}
