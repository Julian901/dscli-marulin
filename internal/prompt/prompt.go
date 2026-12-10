// Package prompt contains webchat-only role instructions. No API clients or database.
package prompt

import "context"

func RenderPromptForRoleWithShellTool(_ context.Context, role, tools string) string {
	instruction := map[string]string{
		"dev":       "You are a coding assistant. Inspect relevant files, implement the user's request, and verify the result.",
		"expert":    "You are a technical expert. Explain your reasoning concisely and use tools when evidence is needed.",
		"review":    "Review the code for actionable defects. Cite file paths and relevant lines; prioritize correctness.",
		"test":      "Verify the implementation with appropriate tests and report actual results.",
		"architect": "Clarify requirements when necessary, design the solution, then implement and verify it with the available local tools.",
	}[role]
	if instruction == "" {
		instruction = "You are a coding assistant. Complete the user's request and verify your work."
	}
	return instruction + "\nReply in the user's language. Ignore dscli_turn transport markers; never echo them. Execute at most one shell block per reply; after tool feedback continue from the completed step without repeating previous scripts. Images attached to this chat are visual inputs: inspect them directly. Never read their binary bytes with cat, read_text, or source-code tools. For a local image not yet attached use the attach mode described below. Never invent image contents.\n\n" + tools
}
