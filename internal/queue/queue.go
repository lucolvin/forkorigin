package queue

import (
	"encoding/json"

	"github.com/hibiken/asynq"
)

const (
	TypeScanRepo = "scan:repo"
)

type ScanRepoPayload struct {
	Forge         string `json:"forge"`
	Owner         string `json:"owner"`
	Name          string `json:"name"`
	CloneURL      string `json:"clone_url"`
	DefaultBranch string `json:"default_branch,omitempty"`
	// Stars, when set by the discovery crawler (which already has it from the
	// search result), lets the scanner skip a per-repo GitHub core-API call.
	Stars *int `json:"stars,omitempty"`
}

func NewScanRepoTask(p ScanRepoPayload) (*asynq.Task, error) {
	b, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	return asynq.NewTask(TypeScanRepo, b), nil
}

func ParseScanRepoPayload(t *asynq.Task) (ScanRepoPayload, error) {
	var p ScanRepoPayload
	err := json.Unmarshal(t.Payload(), &p)
	return p, err
}

func NewClient(redisURL string) (*asynq.Client, error) {
	opt, err := asynq.ParseRedisURI(redisURL)
	if err != nil {
		return nil, err
	}
	return asynq.NewClient(opt), nil
}

func NewServer(redisURL string, concurrency int) (*asynq.Server, error) {
	opt, err := asynq.ParseRedisURI(redisURL)
	if err != nil {
		return nil, err
	}
	return asynq.NewServer(opt, asynq.Config{Concurrency: concurrency}), nil
}

func NewScheduler(redisURL string) (*asynq.Scheduler, error) {
	opt, err := asynq.ParseRedisURI(redisURL)
	if err != nil {
		return nil, err
	}
	return asynq.NewScheduler(opt, nil), nil
}
