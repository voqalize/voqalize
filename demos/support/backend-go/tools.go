package support

import (
	"context"
	"log/slog"
	"slices"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/voice"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// tools are what the model may call. A tool's description and its arguments' tags are
// part of the prompt.
//
// None is NeedsResultNow: every order, item and policy is in the prompt, so no tool knows
// what the model does not. Each shows or records what the model named, and the model says
// its line with the call.
//
// Each tool that moves the screen records the lines that say so, for a turn in which the
// model said nothing (see brain.respond).
func (b *brain) tools() []voice.Tool {
	return []voice.Tool{
		voice.NewTool("open_orders", `Show the shopper's list of past orders on their screen.`, b.openOrders),
		takes("action", voice.NewTool("open_order", `Open one order's detail page on the shopper's screen and get its
items. Use when the shopper refers to something they bought.`, b.openOrder)),
		takes("action", voice.NewTool("highlight_item", `Highlight one line item on the open order so the shopper sees
exactly which item you mean. Use to confirm the item before starting a
return.`, b.highlightItem)),
		takes("action", voice.NewTool("start_diagnostics", `Open a troubleshooting checklist on the shopper's screen for a
broken item. Pass the short labels of the checks you will run, in
order. Ask the first check in the same response as this call.`, b.startDiagnostics)),
		takes("action", voice.NewTool("record_diagnostic", `Record the shopper's answer to one checklist step: marks it done,
shows a one-line summary under it, and advances the highlight to the
next step. Call after the shopper answers each check, in the same
response that asks the next one.`, b.recordDiagnostic)),
		takes("action", voice.NewTool("complete_diagnostics", `Finish the checklist. resolved=true if troubleshooting fixed the
item (no return needed); resolved=false moves the shopper to the
return form.`, b.completeDiagnostics)),
		takes("action", voice.NewTool("start_return", `Begin a return for one item: opens the return form on the
shopper's screen, pre-filled for that item. Call after the shopper
confirms the item and troubleshooting did not fix it — or straight
away, skipping the checklist, if the item is not defective (wrong
item, changed their mind).`, b.startReturn)),
		voice.NewTool("request_photo", `Prompt the shopper to take or upload a photo of the product with
its original box. You are shown the image as soon as it lands and get
the next word, so do not ask them to tell you. Makes the photo button on the return
form stand out. Call after start_return, in the same response as the line
that asks for the photo.`, b.requestPhoto),
		takes("result", voice.NewTool("set_photo_check", `Record the result of verifying the shopper's uploaded photo, once
you have looked at the image in the conversation. Call it in the same
response as the one short sentence that tells the shopper the result.`, b.setPhotoCheck)),
		takes("action", voice.NewTool("fill_return_form", `Fill in the return form fields on the shopper's screen and enable
the submit button. Call only after the photo check has passed, in the
same response as the line asking the shopper to review it and tap
'Confirm & submit return'.`, b.fillReturnForm)),
	}
}

// takes names the one parameter of a tool, which the model reads.
func takes(parameter string, t voice.Tool) voice.Tool {
	t.Param = parameter
	return t
}

func (b *brain) openOrders(ctx context.Context, s *voqalize.Session, _ struct{}) (string, error) {
	slog.InfoContext(ctx, "support: open orders")
	if err := s.Dispatch(OpenOrders{}); err != nil {
		return "", err
	}
	kit.Landed(ctx, "Here are your orders.", "Your orders are on screen.")
	all := make([]kit.Dict, len(orders))
	for i, o := range orders {
		all[i] = o.detail()
	}
	return kit.PyRepr(kit.Dict{{"orders", all}}), nil
}

func (b *brain) openOrder(ctx context.Context, s *voqalize.Session, open OpenOrder) (string, error) {
	o := findOrder(open.OrderID)
	if o == nil {
		return "error: unknown order " + kit.PyRepr(open.OrderID), nil
	}
	slog.InfoContext(ctx, "support: open order", "order", o.ID)
	if err := s.Dispatch(open); err != nil {
		return "", err
	}
	kit.Landed(ctx, "Here's that order.", "The order is open.")
	return kit.PyRepr(kit.Dict{{"order", o.detail()}}), nil
}

// highlightItem does not refuse an item no order has, as Python's does not: the model
// reads that it is highlighted. But the brain has no line for it.
func (b *brain) highlightItem(ctx context.Context, s *voqalize.Session, highlight HighlightItem) (string, error) {
	it := findItem(highlight.ItemID)
	slog.InfoContext(ctx, "support: highlight item", "known", it != nil)
	if err := s.Dispatch(highlight); err != nil {
		return "", err
	}
	name := highlight.ItemID
	if it != nil {
		name = it.Name
		kit.Landed(ctx, "That's the "+name+".", "Here's the "+name+".")
	}
	return kit.PyRepr(kit.Dict{{"status", "highlighted"}, {"item", name}}), nil
}

func (b *brain) startDiagnostics(ctx context.Context, s *voqalize.Session, start StartDiagnostics) (string, error) {
	start.Steps = slices.DeleteFunc(start.Steps, func(step string) bool { return kit.Strip(step) == "" })
	if findOrder(start.OrderID) == nil || findItem(start.ItemID) == nil || len(start.Steps) == 0 {
		return "error: need a valid order, item, and steps", nil
	}
	slog.InfoContext(ctx, "support: start diagnostics", "order", start.OrderID, "item", start.ItemID, "steps", len(start.Steps))
	if err := b.begin(s, start.ItemID, start); err != nil {
		return "", err
	}
	kit.Landed(ctx, "The checklist is on your screen.", "Here are the checks we'll run.")
	return kit.PyRepr(kit.Dict{{"status", "diagnostics_open"}, {"steps", start.Steps}}), nil
}

func (b *brain) recordDiagnostic(ctx context.Context, s *voqalize.Session, record RecordDiagnostic) (string, error) {
	slog.InfoContext(ctx, "support: record diagnostic", "step", record.Step, "result", record.Result)
	if err := s.Dispatch(record); err != nil {
		return "", err
	}
	kit.Landed(ctx, "Noted.", "Got it, that's recorded.")
	return kit.PyRepr(kit.Dict{{"status", "recorded"}, {"step", record.Step}}), nil
}

func (b *brain) completeDiagnostics(ctx context.Context, s *voqalize.Session, complete CompleteDiagnostics) (string, error) {
	slog.InfoContext(ctx, "support: complete diagnostics", "resolved", complete.Resolved)
	if err := s.Dispatch(complete); err != nil {
		return "", err
	}
	if complete.Resolved {
		kit.Landed(ctx, "Glad it's working now.", "Great, no return needed.")
	} else {
		kit.Landed(ctx, "The return form is open.", "Let's get the return started.")
	}
	return kit.PyRepr(kit.Dict{{"status", "diagnostics_complete"}, {"resolved", complete.Resolved}}), nil
}

// startReturn does not check that the item is in that order, as Python's does not.
func (b *brain) startReturn(ctx context.Context, s *voqalize.Session, start StartReturn) (string, error) {
	it := findItem(start.ItemID)
	if findOrder(start.OrderID) == nil || it == nil {
		return "error: unknown order or item", nil
	}
	slog.InfoContext(ctx, "support: start return", "order", start.OrderID, "item", it.ID)
	if err := b.begin(s, it.ID, start); err != nil {
		return "", err
	}
	kit.Landed(ctx, "The return form is open.", "The return for the "+it.Name+" is started.")
	return kit.PyRepr(kit.Dict{{"status", "return_started"}, {"item", it.Name}, {"reason", start.Reason}}), nil
}

// begin has the page open the checklist or the form for an item, and takes the photos to
// come to be of it. Both are one step under the lock, so that of two turns that begin, the
// page and the brain end on the same item.
func (b *brain) begin(s *voqalize.Session, itemID string, open voqalize.Action) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.returning = itemID
	return s.Dispatch(open)
}

func (b *brain) requestPhoto(ctx context.Context, s *voqalize.Session, _ struct{}) (string, error) {
	slog.InfoContext(ctx, "support: request photo")
	if err := s.Dispatch(RequestPhoto{}); err != nil {
		return "", err
	}
	kit.Landed(ctx, "Please take a photo of it with its original box.", "One photo please, the product with its box.")
	return kit.PyRepr(kit.Dict{{"status", "awaiting_photo"}}), nil
}

// PhotoCheckResult is what set_photo_check takes: the page's SetPhotoCheck without
// Passed. That is the brain's to work out, not something to trust the model with.
type PhotoCheckResult struct {
	Matches    bool   `json:"matches" jsonschema:"True if the product in the photo matches the item being returned."`
	BoxPresent bool   `json:"box_present" jsonschema:"True if the original box is visible in the photo."`
	Note       string `json:"note" default:"" jsonschema:"One short line describing what you saw, shown on screen."`
}

// JSONSchemaDescription is what the model reads of the type.
func (PhotoCheckResult) JSONSchemaDescription() string {
	return "What ``set_photo_check`` asks the model for — everything but ``passed``,\n" +
		"which is the brain's own conjunction of the two, not something to trust the\n" +
		"model to compute consistently."
}

func (b *brain) setPhotoCheck(ctx context.Context, s *voqalize.Session, r PhotoCheckResult) (string, error) {
	passed := r.Matches && r.BoxPresent
	slog.InfoContext(ctx, "support: set photo check", "matches", r.Matches, "box", r.BoxPresent)
	if err := s.Dispatch(SetPhotoCheck{Matches: r.Matches, BoxPresent: r.BoxPresent, Passed: passed, Note: r.Note}); err != nil {
		return "", err
	}
	if passed {
		kit.Landed(ctx, "The photo checks out.", "That photo looks good.")
	} else {
		kit.Landed(ctx, "Please retake the photo, with the product and its original box.")
	}
	return kit.PyRepr(kit.Dict{{"status", "recorded"}, {"passed", passed}}), nil
}

func (b *brain) fillReturnForm(ctx context.Context, s *voqalize.Session, form FillReturnForm) (string, error) {
	slog.InfoContext(ctx, "support: fill return form", "refund", form.RefundMethod)
	if err := s.Dispatch(form); err != nil {
		return "", err
	}
	kit.Landed(ctx, "The form is filled in. Please review it and tap Confirm and submit return.",
		"It's all filled in. Have a look, then tap Confirm and submit return.")
	return kit.PyRepr(kit.Dict{{"status", "form_filled"}}), nil
}
