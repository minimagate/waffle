package prompt

import (
	"slices"
	"strings"
)

func Setup(made, docs []string) string {
	target := "AGENTS.md"
	if len(docs) > 0 {
		target = docs[0]
	}
	var sb strings.Builder
	sb.WriteString("Set this repository up for Waffle. ")
	if len(made) > 0 {
		sb.WriteString("Waffle created " + strings.Join(made, ", ") + ": the repository's own skills, agents, commands and guard rules go there over time; do not add to it now. ")
	}
	sb.WriteString("Your part is " + target + " at the repository root: the complete guide every session here reads first. Waffle reads only one instructions file, so it must stand on its own: a new session with only " + target + " should know where everything is and how to build, test and ship a change.\n\n")

	sb.WriteString("Explore before you write, and use agents to map a large codebase when one fits.\n")
	sb.WriteString("1. Read what is written: ")
	var others []string
	for _, d := range docs {
		if d != target {
			others = append(others, d)
		}
	}
	if len(others) > 0 {
		sb.WriteString(strings.Join(others, " and ") + " with any files they import, ")
	}
	sb.WriteString("the README, CONTRIBUTING and docs/. Everything in them that is still true belongs in " + target + ".\n")
	sb.WriteString("2. Map the code: build and package files, CI workflows, scripts and bin/, git hooks, Dockerfiles and Procfiles, example env files, the top levels of folders and the entry points.\n")
	sb.WriteString("3. Learn the conventions from the code and from git log: how a typical feature is laid out, naming, tests, and how commits, branches and pull requests are written.\n")
	sb.WriteString("4. Run the commands you will list when they are quick and safe: install, build, lint, one test file, the whole suite if it is fast. Note what each needs, such as a database, a service or a key. Never run anything that deploys, changes shared data, sends messages or costs money.\n\n")

	if slices.Contains(docs, target) {
		sb.WriteString(target + " exists: rework it in place into the guide below. Keep what is still true, fix what is not, and fill in what is missing.\n\n")
	} else {
		sb.WriteString("Write " + target + " as the guide below.\n\n")
	}
	sb.WriteString("The guide, in this order, leaving out a section only when the repository has nothing for it:\n")
	sb.WriteString("- Overview: what the project is and does in two or three sentences, and the stack with versions.\n")
	sb.WriteString("- Layout: a tree of the main folders and key files, each with a short note on what lives there.\n")
	sb.WriteString("- Commands: setup, run, test (everything and one file), lint, format, build and anything else used daily, in a code block with a comment on each. Mark the ones you ran.\n")
	sb.WriteString("- Architecture: the main parts, how a request or a job flows through them, and where to start for the usual kinds of change.\n")
	sb.WriteString("- Conventions: code style, patterns to follow, how tests are written, and how commits, branches and pull requests are named.\n")
	sb.WriteString("- Environment: the tools and versions needed, environment variables, services and seed data, never secret values.\n")
	sb.WriteString("- Pitfalls: what breaks easily, what is slow, and commands never to run without asking.\n")
	sb.WriteString("In Layout, describe .waffle/ as the place for this repository's skills, agents, commands and guard rules, open to edits.\n\n")
	sb.WriteString("Facts about this repository only: no generic advice, exact paths and commands, short lines. Make it as long as it must be to be complete and no longer, usually 80 to 200 lines.\n\n")
	sb.WriteString("If a repeated task deserves a skill, an agent or a /command in .waffle/, or a dangerous command deserves a guard.deny pattern in .waffle/settings.toml, suggest it in one line of your reply; do not create it.\n\n")
	sb.WriteString("End with what you wrote and which commands you verified, in a few lines.")
	return sb.String()
}
