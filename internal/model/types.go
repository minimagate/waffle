package model

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

type Role string

const (
	User      Role = "user"
	Assistant Role = "assistant"
)

type BlockType string

const (
	Text       BlockType = "text"
	Reasoning  BlockType = "reasoning"
	ToolCall   BlockType = "tool_call"
	ToolResult BlockType = "tool_result"
	Image      BlockType = "image"
)

type Block struct {
	Type      BlockType       `json:"type"`
	Text      string          `json:"text,omitempty"`
	Provider  string          `json:"provider,omitempty"`
	CallID    string          `json:"call_id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Args      json.RawMessage `json:"args,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
	MediaType string          `json:"media_type,omitempty"`
	Data      string          `json:"data,omitempty"`
	Path      string          `json:"path,omitempty"`
	Signature string          `json:"signature,omitempty"`
}

type Message struct {
	Role   Role    `json:"role"`
	Blocks []Block `json:"blocks"`
	Finish string  `json:"finish,omitempty"`
}

func (m Message) Text() string {
	var sb strings.Builder
	for _, b := range m.Blocks {
		if b.Type == Text {
			if sb.Len() > 0 {
				sb.WriteByte('\n')
			}
			sb.WriteString(b.Text)
		}
	}
	return sb.String()
}

func (b Block) Said() bool {
	return b.Type == Text && b.Path == "" && !strings.HasPrefix(b.Text, "<waffle>")
}

func (m Message) Said() string {
	var parts []string
	for _, b := range m.Blocks {
		if b.Said() {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func (m Message) Calls() []Block {
	var out []Block
	for _, b := range m.Blocks {
		if b.Type == ToolCall {
			out = append(out, b)
		}
	}
	return out
}

var imageTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp"}

func ImageType(path string) string { return imageTypes[strings.ToLower(filepath.Ext(path))] }

func UserText(s string) Message {
	return Message{Role: User, Blocks: []Block{{Type: Text, Text: s}}}
}

type ToolSchema struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type Request struct {
	System      string
	Messages    []Message
	Tools       []ToolSchema
	Effort      string
	MaxTokens   int
	Temperature *float64
	Session     string
	OneShot     bool
}

type Usage struct {
	In         int     `json:"in"`
	Out        int     `json:"out"`
	CacheRead  int     `json:"cache_read"`
	CacheWrite int     `json:"cache_write,omitempty"`
	Cost       float64 `json:"cost"`
	HasCost    bool    `json:"has_cost"`
}

type CallDelta struct {
	Index int
	ID    string
	Name  string
	Args  string
}

type Delta struct {
	Text      string
	Reasoning string
	Signature string
	Redacted  string
	Thought   bool
	Call      *CallDelta
	Usage     *Usage
	Finish    string
	Err       error
}
