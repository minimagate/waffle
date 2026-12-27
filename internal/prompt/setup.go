package prompt

import "strings"

func Setup(made []string, existing string) string {
	target := "AGENTS.md"
	if existing == "WAFFLE.md" {
		target = existing
	}
	var sb strings.Builder
	sb.WriteString("Set this repository up for Waffle. ")
	if len(made) > 0 {
		sb.WriteString("Waffle already created " + strings.Join(made, ", ") + "; ")
	} else {
		sb.WriteString(".agents/ is already in place; ")
	}
	sb.WriteString("leave .agents alone. Your part is " + target + " at the repository root: the instructions every agent session here reads first.\n\n")
	sb.WriteString("1. Explore before you write: the README, build and package files, the folder layout, how to build, test, lint and run, and the recent git history for conventions. Run the commands you will list if they are quick and safe, so they are verified.\n")
	switch existing {
	case "WAFFLE.md":
		sb.WriteString("2. WAFFLE.md exists and Waffle reads it instead of AGENTS.md: improve it in place, keep what is still true, and fix what is not.\n")
	case "AGENTS.md":
		sb.WriteString("2. AGENTS.md exists: improve it in place, keep what is still true, and fix what is not.\n")
	case "CLAUDE.md":
		sb.WriteString("2. Only CLAUDE.md exists, and AGENTS.md will replace it for Waffle: read it, and carry over into AGENTS.md everything that is still true. Leave CLAUDE.md as it is.\n")
	default:
		sb.WriteString("2. Create AGENTS.md.\n")
	}
	sb.WriteString("3. Keep it short, about 60 lines at most: what the project is in two sentences, the exact commands that matter, the layout in a few lines, conventions that are not obvious from the code, and known pitfalls. Facts only, no generic advice, and nothing that only one harness understands.\n")
	sb.WriteString("4. If a task that repeats here deserves a /command, a skill or a project agent in .agents/, suggest it in one line of your reply, not in " + target + "; do not create it.\n\n")
	sb.WriteString("End with what you wrote, in a few lines.")
	return sb.String()
}
