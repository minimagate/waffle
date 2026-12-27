package prompt

func Setup(existing string) string {
	target := "AGENTS.md"
	if existing == "WAFFLE.md" {
		target = existing
	}
	s := "Set this repository up for every coding agent that works in it. Your part is " + target + " at the repository root: the instructions every session here reads first.\n\n"
	s += "1. Explore before you write: the README, build and package files, the folder layout, how to build, test, lint and run, and the recent git history for conventions. Run the commands you will list if they are quick and safe, so they are verified.\n"
	switch existing {
	case "WAFFLE.md":
		s += "2. WAFFLE.md exists and Waffle reads it instead of AGENTS.md: improve it in place, keep what is still true, and fix what is not.\n"
	case "AGENTS.md":
		s += "2. AGENTS.md exists: improve it in place, keep what is still true, and fix what is not.\n"
	case "CLAUDE.md":
		s += "2. Only CLAUDE.md exists, and AGENTS.md will replace it for Waffle: read it, and carry over into AGENTS.md everything that is still true. Leave CLAUDE.md as it is.\n"
	default:
		s += "2. Create AGENTS.md.\n"
	}
	s += "3. Keep it short, about 60 lines at most: what the project is in two sentences, the exact commands that matter, the layout in a few lines, conventions that are not obvious from the code, and known pitfalls. Facts only, no generic advice, and nothing that only one harness understands.\n"
	s += "4. If a task that repeats here deserves a skill, an agent or a /command in .agents/, suggest it in one line of your reply, not in " + target + "; do not create it.\n\n"
	s += "End with what you wrote, in a few lines."
	return s
}
