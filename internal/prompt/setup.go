package prompt

import "strings"

func Setup(made, otherDocs []string, hasWaffle bool) string {
	var sb strings.Builder
	sb.WriteString("Set this repository up for Waffle. ")
	if len(made) > 0 {
		sb.WriteString("Waffle already created " + strings.Join(made, ", ") + "; ")
	} else {
		sb.WriteString(".waffle/ is already in place; ")
	}
	sb.WriteString("leave .waffle alone. Your part is WAFFLE.md at the repository root: the instructions every Waffle session here reads first.\n\n")
	sb.WriteString("1. Explore before you write: the README, build and package files, the folder layout, how to build, test, lint and run, and the recent git history for conventions. Run the commands you will list if they are quick and safe, so they are verified.\n")
	for _, doc := range otherDocs {
		sb.WriteString("2. Waffle also reads " + doc + ", and it comes first. Read it, and put in WAFFLE.md only what it misses or what is specific to working with Waffle; never repeat it. If it already covers everything, write a short WAFFLE.md that says so and adds nothing else.\n")
	}
	if len(otherDocs) == 0 {
		sb.WriteString("2. There is no AGENTS.md or CLAUDE.md, so WAFFLE.md is the whole guide.\n")
	}
	if hasWaffle {
		sb.WriteString("3. WAFFLE.md exists: improve it in place, keep what is still true, and fix what is not.\n")
	} else {
		sb.WriteString("3. Create WAFFLE.md.\n")
	}
	sb.WriteString("4. Keep it short, about 60 lines at most: what the project is in two sentences, the exact commands that matter, the layout in a few lines, conventions that are not obvious from the code, and known pitfalls. Facts only, no generic advice.\n")
	sb.WriteString("5. If a task that repeats here deserves a /command or a project agent in .waffle/, suggest it in one line of your reply, not in WAFFLE.md; do not create it.\n\n")
	sb.WriteString("End with what you wrote, in a few lines.")
	return sb.String()
}
