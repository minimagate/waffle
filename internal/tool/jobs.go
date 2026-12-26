package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	JobAgent   = "agent"
	JobCommand = "command"

	Running = "running"
	Done    = "done"
	Failed  = "failed"
	Stopped = "stopped"
)

type Job struct {
	ID      string
	Kind    string
	Label   string
	Owner   string
	Started time.Time
	Ended   time.Time
	State   string
	Detail  string
}

type jobEntry struct {
	Job
	stop func()
	send func(ctx context.Context, text string) Result
}

type Jobs struct {
	mu    sync.Mutex
	list  []*jobEntry
	count map[string]int
}

func NewJobs() *Jobs { return &Jobs{count: map[string]int{}} }

func (j *Jobs) Add(prefix string, job Job, stop func(), send func(context.Context, string) Result) string {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.count[prefix]++
	job.ID = fmt.Sprintf("%s%d", prefix, j.count[prefix])
	job.State = Running
	job.Started = time.Now()
	j.list = append(j.list, &jobEntry{Job: job, stop: stop, send: send})
	return job.ID
}

func (j *Jobs) find(id string) *jobEntry {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, e := range j.list {
		if strings.ToLower(e.ID) == id {
			return e
		}
	}
	return nil
}

func (j *Jobs) Get(id string) (Job, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if e := j.find(id); e != nil {
		return e.Job, true
	}
	return Job{}, false
}

func (j *Jobs) Set(id, state, detail string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	e := j.find(id)
	if e == nil {
		return
	}
	if e.State == Stopped && state != Running {
		state = Stopped
	}
	e.State = state
	if detail != "" {
		e.Detail = detail
	}
	if state == Running {
		e.Ended = time.Time{}
	} else {
		e.Ended = time.Now()
	}
}

func (j *Jobs) List(owner string) []Job {
	j.mu.Lock()
	defer j.mu.Unlock()
	var out []Job
	for _, e := range j.list {
		if owner == "" || e.Owner == owner {
			out = append(out, e.Job)
		}
	}
	return out
}

func (j *Jobs) Stop(id, owner string) (Job, error) {
	j.mu.Lock()
	e := j.find(id)
	if e == nil || owner != "" && e.Owner != owner {
		j.mu.Unlock()
		return Job{}, fmt.Errorf("no job %q; list the jobs to see their ids", id)
	}
	if e.State != Running {
		j.mu.Unlock()
		return e.Job, fmt.Errorf("%s already %s", e.ID, e.State)
	}
	e.State, e.Ended = Stopped, time.Now()
	stop, job := e.stop, e.Job
	j.mu.Unlock()
	if stop != nil {
		stop()
	}
	return job, nil
}

func (j *Jobs) StopOwned(owner string) {
	for _, job := range j.List(owner) {
		if job.Owner == owner && job.State == Running {
			_, _ = j.Stop(job.ID, "")
		}
	}
}

func (j *Jobs) StopAll() []Job {
	var stopped []Job
	for _, job := range j.List("") {
		if job.State == Running {
			if s, err := j.Stop(job.ID, ""); err == nil {
				stopped = append(stopped, s)
			}
		}
	}
	return stopped
}

func (j *Jobs) Send(ctx context.Context, id, owner, text string) Result {
	j.mu.Lock()
	e := j.find(id)
	if e == nil || owner != "" && e.Owner != owner {
		j.mu.Unlock()
		return Errorf("no job %q; list the jobs to see their ids", id)
	}
	send, kind := e.send, e.Kind
	j.mu.Unlock()
	if send == nil {
		return Errorf("%s is a %s; only agents take messages", id, kind)
	}
	return send(ctx, text)
}

func (j Job) Line() string {
	took := time.Since(j.Started)
	if !j.Ended.IsZero() {
		took = j.Ended.Sub(j.Started)
	}
	line := fmt.Sprintf("%s · %s · %s %s · %s", j.ID, j.Kind, j.State, took.Round(time.Second), j.Label)
	if j.Detail != "" {
		line += " · " + j.Detail
	}
	return line
}

type JobsTool struct{}

func (JobsTool) Name() string   { return "jobs" }
func (JobsTool) Effect() Effect { return Agent }
func (JobsTool) Description() string {
	return "Manage what runs in the background: the agents you sent and the commands you started with bash background. list shows every job with its id, state and output or last answer. send gives a running agent a message it reads at its next step, such as a correction or more context, or wakes a finished agent with a follow-up; it keeps everything it already learned. stop ends a running agent or command at once."
}
func (JobsTool) Schema() json.RawMessage {
	return schema(`"action":{"type":"string","enum":["list","send","stop"]},"id":{"type":"string","description":"The job id from list or from the call that started it, such as scout-1 or bg2"},"message":{"type":"string","description":"For send: the complete message to the agent"}`, "action")
}

func (JobsTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		Action  string `json:"action"`
		ID      string `json:"id"`
		Message string `json:"message"`
	}
	if err := decode(input, &in); err != nil {
		return Errorf("%v", err)
	}
	if env.Jobs == nil {
		return Errorf("jobs are not available here")
	}
	if in.Action != "list" && strings.TrimSpace(in.ID) == "" {
		return Errorf("%s needs the job id", in.Action)
	}
	switch in.Action {
	case "list":
		jobs := env.Jobs.List(env.Owner)
		if len(jobs) == 0 {
			return Result{Content: "No jobs in this session."}
		}
		var lines []string
		for _, j := range jobs {
			lines = append(lines, j.Line())
		}
		return Result{Content: strings.Join(lines, "\n")}
	case "stop":
		job, err := env.Jobs.Stop(in.ID, env.Owner)
		if err != nil {
			return Errorf("%v", err)
		}
		return Result{Content: fmt.Sprintf("Stopped %s (%s).", job.ID, job.Label)}
	case "send":
		if strings.TrimSpace(in.Message) == "" {
			return Errorf("send needs a message")
		}
		return env.Jobs.Send(ctx, in.ID, env.Owner, in.Message)
	}
	return Errorf("action must be list, send or stop")
}
