package interviewbot

// This file is the contract with the page: `voqalize types` reads it and writes
// frontend/src/actions.gen.ts. The generator copies a doc comment on an action or on a
// field into that file, so what is only for Go readers stands apart from the
// declaration, as here.

// Rendered by the `/interview` progress rail when the interviewer moves on
// to the next section. `index`/`is_last` are the brain's own pointer, not
// the model's count — the UI cannot recompute either from the conversation.
type SectionChanged struct {
	Index  int    `json:"index"`
	Key    string `json:"key"`
	Title  string `json:"title"`
	IsLast bool   `json:"is_last"`
}

func (SectionChanged) ActionName() string { return "section_changed" }

// Rendered when the interview ends. `summary` is also this tool's whole
// parameter — the model's own performance summary is what the app renders.
type InterviewCompleted struct {
	// A brief overall summary of the candidate's performance.
	Summary string `json:"summary" default:"" jsonschema:"A brief overall summary of the candidate's performance."`
}

func (InterviewCompleted) ActionName() string { return "interview_completed" }

// JSONSchemaDescription is what the model reads of the type: it is also the arguments of
// mark_interview_completed.
func (InterviewCompleted) JSONSchemaDescription() string {
	return "Rendered when the interview ends. ``summary`` is also this tool's whole\n" +
		"parameter — the model's own performance summary is what the app renders."
}
