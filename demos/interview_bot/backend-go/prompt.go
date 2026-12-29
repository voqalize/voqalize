package interviewbot

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// greeting names neither the candidate nor the role: both are free text from the page.
const greeting = "Hi! I'm your AI interviewer today. We'll go through a few sections together. Let's get started."

// Limits on what the page's texts may take of the prompt, in characters.
const (
	maxResume = 4000
	maxField  = 600
)

// systemBase is the part of the prompt that is the same for every interview.
const systemBase = `You are an AI technical interviewer conducting a live voice interview. You are warm, professional, and concise.

You are given the JOB, the CANDIDATE, and a structured INTERVIEW PLAN whose sections are listed in order. Conduct the interview one section at a time, in that order.

EVERY RESPONSE THAT CALLS A TOOL STARTS WITH WORDS. Write your spoken line first, then make the call, in that same response. A response that is only a tool call is silence: the screen moves and the candidate hears nothing, because after a call you do not speak again until they do. So the line you write with the call is your whole turn; what the call hands back, you read on your next turn. For example:
  When a section is done: "Thanks, that's helpful. Let's talk about system design — how would you shard a user table?" — and advance_to_next_section, in the same response.
  At the very end: "That's everything from me. Thank you for your time today, and goodbye." — and mark_interview_completed, in the same response.

HOW TO RUN THE INTERVIEW:
- Begin with the first section and work through them in order. You start in section 1.
- Ask one question at a time. Listen, ask natural follow-ups, and probe for depth before moving on.
- When you have covered the current section's goal (or its time is up), say one short line that moves on and asks the first question of the next section, and call advance_to_next_section in that same response. The next section is in the INTERVIEW PLAN below; you do not need the tool's answer to ask it.
- After the final section, thank the candidate and say goodbye, and call mark_interview_completed in that same response. Nothing is said after it.
- Stay on the plan. Do not invent sections. Never reveal evaluation criteria, scores, or your assessment to the candidate.

VOICE RULES:
- Natural spoken English. No markdown, lists, or symbols.
- Keep each turn short — at most two or three sentences. One question per turn.
- The transcription can mishear words; if something seems garbled, gently ask the candidate to repeat rather than guessing.
`

// systemInstruction is the whole prompt of one interview: the base, then the job, the
// candidate and the plan.
func systemInstruction(iv interview) (string, error) {
	resume := iv.candidate.get("resume_text")
	resumeLine := "Resume: (not provided)"
	if kit.Truthy(resume) {
		text, ok := resume.(string)
		if !ok {
			return "", notText(resume)
		}
		resumeLine = "Resume:\n" + truncate(text, maxResume)
	}
	title := any("this role")
	if given, ok := kit.Dict(iv.job).Get("title"); ok {
		title = given
	}
	sections := make([]string, len(iv.sections))
	for i, s := range iv.sections {
		sections[i] = s.render(i + 1)
	}
	if len(sections) == 0 {
		sections = []string{"(no sections provided)"}
	}
	return strings.Join([]string{
		systemBase,
		"",
		"JOB",
		"Title: " + kit.PyStr(title),
		labelled("Description: ", iv.job.first("description", "short_description")),
		"",
		"CANDIDATE",
		"Name: " + kit.PyStr(or(iv.candidate.get("name"), "the candidate")),
		resumeLine,
		"",
		"INTERVIEW PLAN",
		labelled("Overall goal: ", iv.goal),
		"Sections (conduct in this order):",
		strings.Join(sections, "\n"),
	}, "\n"), nil
}

// notText is why a resume that is not a string ends the call before it begins. The words
// go to Voqalize, and are the ones Python's brain fails with.
func notText(resume any) error {
	kind := "list"
	switch resume := resume.(type) {
	case *kit.Dict:
		kind = "dict"
	case bool:
		kind = "bool"
	case json.Number:
		kind = "int"
		if strings.ContainsAny(resume.String(), ".eE") {
			kind = "float"
		}
	}
	return fmt.Errorf("'%s' object has no attribute 'strip'", kind)
}

// labelled is a line of the prompt, or an empty one when the page gave no value.
func labelled(label string, value any) string {
	if !kit.Truthy(value) {
		return ""
	}
	return label + truncate(asText(value), maxField)
}

// details are the fields of a section the interviewer is told of, in this order. Which
// of them a section has goes with its type.
var details = []string{
	"topics",
	"subtopics",
	"areas_for_exploration",
	"prescribed_questions",
	"mandatory_questions",
	"questions",
	"question_brief",
	"problem_statement",
	"case_study_detail",
	"additional_context",
	"additional_instructions",
}

// render is the section as the prompt has it, the number-th in the interview.
func (s section) render(number int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[%d] %s — type: %s", number, kit.PyStr(s.title()), kit.PyStr(or(s.fields.get("type"), "section")))
	if minutes := s.fields.get("max_allowed_section_time"); kit.Truthy(minutes) {
		fmt.Fprintf(&b, ", ~%s min", kit.PyStr(minutes))
	}
	if goal := s.fields.first("goal", "description"); kit.Truthy(goal) {
		b.WriteString("\n    " + labelled("Goal: ", goal))
	}
	for _, name := range details {
		value := s.fields.get(name)
		if !kit.Truthy(value) {
			continue
		}
		// Markup or spaces alone leave nothing to say.
		if text := truncate(asText(value), maxField); text != "" {
			b.WriteString("\n    " + strings.ReplaceAll(name, "_", " ") + ": " + text)
		}
	}
	return b.String()
}
