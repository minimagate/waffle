package client

import (
	"fmt"
	"io"
	"strings"
)

type Core interface {
	Submit(Input)
	Events() <-chan Event
}

func Headless(core Core, in Input, out, errOut io.Writer, verbose bool) int {
	core.Submit(in)
	var text strings.Builder
	for ev := range core.Events() {
		switch ev.Kind {
		case TextDelta:
			if ev.Agent == "" {
				text.WriteString(ev.Text)
			}
		case ToolStart:
			if ev.Agent == "" {
				text.Reset()
			}
			if verbose {
				fmt.Fprintf(errOut, "%s· %s %s\n", indent(ev.Agent), ev.Call.Name, clipLine(Summary(ev.Call.Name, ev.Call.Args), 140))
			}
		case ToolEnd:
			if verbose && ev.Result != nil {
				mark := "✓"
				if ev.Result.IsError {
					mark = "✗"
				}
				fmt.Fprintf(errOut, "%s  %s %s  [%s]\n", indent(ev.Agent), mark, clipLine(firstLine(ev.Result.Content), 120), ev.Result.By)
			}
		case CallBlocked:
			fmt.Fprintf(errOut, "%s⊘ blocked %s %s: %s\n", indent(ev.Agent), ev.Call.Name, clipLine(Summary(ev.Call.Name, ev.Call.Args), 120), ev.Reason)
		case AgentStart:
			if verbose {
				fmt.Fprintf(errOut, "@%s started\n", ev.Agent)
			}
		case AgentEnd:
			if verbose {
				fmt.Fprintf(errOut, "@%s done\n", ev.Agent)
			}
		case Retrying:
			if ev.Agent == "" {
				text.Reset()
			}
			fmt.Fprintf(errOut, "%s· %s\n", indent(ev.Agent), ev.Text)
		case Notice:
			fmt.Fprintf(errOut, "· %s\n", ev.Text)
		case BackgroundDone:
			if verbose {
				fmt.Fprintf(errOut, "· background done: %s (%s)\n", ev.Text, ev.Reason)
			}
		case TurnEnd:
			if t := strings.TrimSpace(text.String()); t != "" {
				fmt.Fprintln(out, t)
			}
			if ev.End == EndError {
				fmt.Fprintf(errOut, "error: %v\n", ev.Err)
			}
			return exitCode(ev.End)
		}
	}
	return 1
}

func indent(agent string) string {
	if agent == "" {
		return ""
	}
	return "  @" + agent + " "
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}

func clipLine(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
