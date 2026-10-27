package sandbox

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"server-greate/internal/agent"
)

var imageName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/@-]{0,255}$`)
var containerID = regexp.MustCompile(`^[a-f0-9]{64}$`)

type DockerProvider struct {
	image string
}

var _ agent.SandboxProvider = (*DockerProvider)(nil)

func NewDockerProvider(image string) (*DockerProvider, error) {
	if !imageName.MatchString(image) {
		return nil, errors.New("a valid preinstalled Docker image is required")
	}
	return &DockerProvider{image: image}, nil
}

func (p *DockerProvider) Acquire(ctx context.Context, taskID, environment string) (agent.SandboxLease, error) {
	if taskID == "" || environment == "" {
		return nil, errors.New("task and environment are required")
	}
	cmd := exec.CommandContext(ctx, "docker", "run", "--detach", "--pull", "never",
		"--network", "none", "--read-only", "--cap-drop", "ALL",
		"--security-opt", "no-new-privileges", "--pids-limit", "64",
		"--memory", "256m", "--label", "server-greate.task="+taskID,
		"--entrypoint", "sleep", p.image, "3600")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("start Docker sandbox: %w: %s", err, strings.TrimSpace(string(output)))
	}
	id := strings.TrimSpace(string(output))
	if !containerID.MatchString(id) {
		return nil, errors.New("Docker returned an invalid container ID")
	}
	lease := &DockerLease{id: id}
	if err := ctx.Err(); err != nil {
		return nil, errors.Join(err, lease.Close())
	}
	return lease, nil
}

type containerKey struct{}

// ContainerID identifies the isolated container for a sandbox-aware adapter.
func ContainerID(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(containerKey{}).(string)
	return id, ok && containerID.MatchString(id)
}

type DockerLease struct {
	id   string
	once sync.Once
	err  error
}

func (l *DockerLease) Context(ctx context.Context) context.Context {
	return context.WithValue(ctx, containerKey{}, l.id)
}

func (l *DockerLease) Close() error {
	l.once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		output, err := exec.CommandContext(ctx, "docker", "rm", "--force", l.id).CombinedOutput()
		if err != nil {
			l.err = fmt.Errorf("remove Docker sandbox: %w: %s", err, strings.TrimSpace(string(output)))
		}
	})
	return l.err
}
