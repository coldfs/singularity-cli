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
		var errBody struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(data, &errBody) == nil && errBody.Message != "" {
			return nil, fmt.Errorf("QA-panel %s %s: HTTP %d: %s", method, path, resp.StatusCode, errBody.Message)
		}
		return nil, fmt.Errorf("QA-panel %s %s: HTTP %d", method, path, resp.StatusCode)
	}
	return data, nil
}

type DeployProject struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	SkydeployID string `json:"skydeployId"`
}

func (c *Client) Projects() ([]DeployProject, error) {
	data, err := c.do(http.MethodGet, "/deploy/projects", nil)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Projects []DeployProject `json:"projects"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("проекты деплоя: некорректный ответ: %w", err)
	}
	return resp.Projects, nil
}

type Job struct {
	ProjectName string         `json:"projectName"`
	Status      string         `json:"status"`
	BuildURL    string         `json:"buildUrl"`
	BuildNumber int            `json:"buildNumber"`
	Parameters  map[string]any `json:"parameters"`
}

// Branch — ветка джобы из параметров пайплайна.
func (j Job) Branch() string {
	s, _ := j.Parameters["BRANCH_NAME"].(string)
	return s
}

// Jobs возвращает джобы Тестового сервера, свежие первыми.
func (c *Client) Jobs(server string) ([]Job, error) {
	data, err := c.do(http.MethodGet, "/server/"+server+"/jobs", nil)
	if err != nil {
		return nil, err
	}
	var jobs []Job
	if err := json.Unmarshal(data, &jobs); err != nil {
		return nil, fmt.Errorf("джобы сервера %s: некорректный ответ: %w", server, err)
	}
	return jobs, nil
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

// RunJob запускает деплой ветки Проекта деплоя на Тестовый сервер.
// Запуск асинхронный: ответ не содержит buildUrl, джобу ищет FindJob.
func (c *Client) RunJob(serverID, projectID int, branch, envName string, debug bool) error {
	_, err := c.do(http.MethodPost, "/job/run", map[string]any{
		"serverId":   serverID,
		"project":    projectID,
		"branchName": branch,
		"envName":    envName,
		"debug":      debug,
	})
	return err
}

// activeJobStatuses — статусы ещё не завершившейся джобы.
var activeJobStatuses = map[string]bool{
	"in_process": true, "pending": true, "running": true, "queued": true,
}

// FindJob опрашивает список джоб сервера, пока свежезапущенная джоба
// (совпадение по имени проекта, ветке и активному статусу) не появится.
func (c *Client) FindJob(server, jobName, branch string, attempts int, delay time.Duration) (*Job, error) {
	for i := 0; i < attempts; i++ {
		if i > 0 {
			time.Sleep(delay)
		}
		jobs, err := c.Jobs(server)
		if err != nil {
			return nil, err
		}
		for _, j := range jobs {
			if j.ProjectName == jobName && j.Branch() == branch && activeJobStatuses[j.Status] {
				return &j, nil
			}
		}
	}
	return nil, fmt.Errorf("джоба %s (%s) не появилась в списке джоб сервера %s", jobName, branch, server)
}

// terminalJobStatus сводит статус джобы к терминальному исходу:
// "success"/"failed"; done=false — джоба ещё идёт.
func terminalJobStatus(status string) (result string, done bool) {
	switch status {
	case "success":
		return "success", true
	case "failure", "failed", "canceled", "cancelled":
		return "failed", true
	}
	return "", false
}

// WaitJob опрашивает джобу по buildUrl до терминального статуса.
// onPoll вызывается после каждого опроса (прогресс для пользователя).
func (c *Client) WaitJob(server, buildURL string, interval, timeout time.Duration, onPoll func(status string)) (string, error) {
	deadline := time.Now().Add(timeout)
	for {
		jobs, err := c.Jobs(server)
		if err != nil {
			return "", err
		}
		status := ""
		for _, j := range jobs {
			if j.BuildURL == buildURL {
				status = j.Status
				break
			}
		}
		if onPoll != nil {
			onPoll(status)
		}
		if result, done := terminalJobStatus(status); done {
			return result, nil
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("таймаут ожидания джобы %s (последний статус: %s)", buildURL, status)
		}
		time.Sleep(interval)
	}
}

func (c *Client) Recreate(serverID int) error {
	_, err := c.do(http.MethodPost, "/server-control/recreate",
		map[string]any{"serverId": serverID, "saveDb": false, "reason": []string{}})
	return err
}
