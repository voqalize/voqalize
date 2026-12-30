package sugar

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/voice"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// tools are what the model may call. A tool's description and its arguments' tags are
// part of the prompt.
//
// Only read_screen is NeedsResultNow: the coach cannot say a correct word about what is
// logged or ticked without it. Every other tool shows what the model itself wrote, so the
// line it says with the call is its whole reply, and it reads the result with the patient's
// next words. The results say "ok" and little more, since the model pays for them on every
// turn after.
func (b *brain) tools() []voice.Tool {
	all := []voice.Tool{
		voice.NeedsResultNow(voice.NewTool("read_screen", `What the patient is looking at right now — everything logged today, the
med ticks, the sensor card, and anything they tapped by hand.

Call it before you act on or refer to something already on screen, and
whenever you are told they changed it themselves. It is free — it reads this
session's own state, takes no floor, says nothing, and moves nothing — and
its answer comes back to you at once, so call it without speaking first.`, b.readScreen)),
		kit.Takes("meal", voice.NewTool("log_meal", `Log a meal the patient just described — it appears in their food log with
your calorie estimates. Call it the moment they finish describing it, in the
same response as your words and after them; call again with corrected items if they
amend. Item names in English.`, b.logMeal)),
		kit.Takes("activity", voice.NewTool("log_activity", `Log physical activity the patient did, or commits to doing right now —
it appears in their activity log.`, b.logActivity)),
		kit.Takes("med", voice.NewTool("mark_medication", `Mark one of today's planned medications as taken, missed, or skipped, as
the patient confirms. Use the name exactly as it appears in the care plan.
Call once per medication.`, b.markMedication)),
		kit.Takes("chart", voice.NewTool("show_glucose", `Bring the day's glucose chart on screen, optionally zoomed to one event.
Call it in the same response as your question about a reading ("what did
you have around two?"), so the chart lands on the moment you mean as you
ask.`, b.showGlucose)),
		kit.Takes("video", voice.NewTool("play_video", `Play a video from the in-app library (ids in the PATIENT CONTEXT) inside
the app, with sound. Introduce it in a few words, in the same response,
before calling.`, b.playVideo)),
		voice.NewTool("pause_video", `Pause the playing video, e.g. when the patient wants to talk.`, b.pauseVideo),
		voice.NewTool("resume_video", `Resume the paused video.`, b.resumeVideo),
		kit.Takes("commitment", voice.NewTool("set_commitment", `Save the ONE small commitment the patient makes for tomorrow. It appears
on their summary and you will see it in the next call's context. Their
words, in English.`, b.setCommitment)),
		kit.Takes("flag", voice.NewTool("flag_for_care_team", `Flag a medical question or concern to the patient's care team — anything
you must not answer yourself (doses, symptoms, interpreting readings, diet
changes beyond the plan). A chip appears on screen; tell the patient you are
flagging it in the line you say in the same response, before calling.`, b.flagForCareTeam)),
		voice.NewTool("show_sensor_renewal", `Put the glucose-sensor replacement card on screen — only when the context
says the sensor has expired. The patient can confirm by voice or by tapping
the card themselves.`, b.showSensorRenewal),
		voice.NewTool("confirm_sensor_order", `Place the sensor replacement order, after the patient clearly agrees BY
VOICE. If they tapped the card themselves the screen state shows it — do
not call this too.`, b.confirmSensorOrder),
		kit.Takes("summary", voice.NewTool("show_summary", `Show the end-of-call summary card as you wrap up: the day in a few lines,
plus the commitment. Say your goodbye and call this in the same response.
Lines in English.`, b.showSummary)),
		kit.Takes("target", voice.NewTool("highlight", `Scroll to and briefly highlight one section of the patient's screen, so
their eye follows you.`, b.highlight)),
		kit.Takes("to", voice.NewTool("switch_language", `Switch the conversation language when the patient asks. In the same
response, acknowledge their request in one short sentence in the language
the call is in now, before calling — it is spoken before the voice changes.`, b.switchLanguage)),
	}
	for i := range all {
		all[i] = private(all[i])
	}
	return all
}

// private has a tool that fails say so in its result. The SDK logs the text of an error,
// and with it all the call's arguments: here what the patient ate, took and asked their
// doctor. The model still reads what was wrong, and can call again.
//
// Python returns an error there, which the model reads under "error" and not "result".
func private(t voice.Tool) voice.Tool {
	run := t.Fn
	t.Fn = func(ctx context.Context, s *voqalize.Session, args json.RawMessage) (any, error) {
		result, err := run(ctx, s, args)
		if err != nil {
			slog.WarnContext(ctx, "sugar: a tool call failed", "tool", t.Name)
			return "error: " + err.Error(), nil
		}
		return result, nil
	}
	return t
}

// readScreen gives the model the screen as it is now, and from then on lets it act on it.
func (b *brain) readScreen(ctx context.Context, _ *voqalize.Session, _ struct{}) (string, error) {
	b.mu.Lock()
	version, prose := b.screen.Version(), b.phone.prose()
	b.mu.Unlock()
	slog.InfoContext(ctx, "sugar: read screen", "version", version)
	return prose, b.gets(ctx, version)
}

// gets counts a version of the screen as read, unless it has moved since. It is the last thing
// before the model gets it, and a turn that was cut does not count: the SDK drops its result.
func (b *brain) gets(ctx context.Context, version int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if b.screen.Version() == version {
		b.screen.Read()
	}
	return nil
}

// move is one thing the coach does to the phone.
type move struct {
	action voqalize.Action
	// says is the kind of line for a turn in which the model said nothing.
	says kit.PhraseKind
	// change makes the brain's picture of the phone what the action makes the phone; nil
	// when it only points at something. After an error nothing is shown.
	change func(*phone) error
	// aimed is for a move at something already on screen. It is refused while the model has
	// not read what the patient last did there.
	aimed bool
}

// show makes a move, on the phone and in the brain's picture of it, in one step. It returns
// what the model reads: "ok", or why the move was refused.
func (b *brain) show(ctx context.Context, s *voqalize.Session, m move) (string, error) {
	language, refused, err := b.make(s, m)
	if refused != "" || err != nil {
		return refused, err
	}
	kit.Landed(ctx, kit.Phrase(spoken[language], m.says)...)
	return "ok", nil
}

// make is the part of show under the lock. language is what the call was in then.
func (b *brain) make(s *voqalize.Session, m move) (language LanguageName, refused string, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if m.aimed {
		if stale := b.screen.Stale(); stale != "" {
			return "", stale, nil
		}
	}
	if m.change != nil {
		if err := m.change(&b.phone); err != nil {
			return "", "", err
		}
	}
	return b.language, "", s.Dispatch(m.action)
}

func (b *brain) logMeal(ctx context.Context, s *voqalize.Session, meal LogMeal) (string, error) {
	for _, item := range meal.Items {
		meal.TotalCalories += item.Calories
	}
	result, err := b.show(ctx, s, move{action: meal, says: kit.Done, change: func(p *phone) error { return p.logMeal(meal) }})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s, %d calories", result, meal.TotalCalories), nil
}

func (b *brain) logActivity(ctx context.Context, s *voqalize.Session, activity LogActivity) (string, error) {
	return b.show(ctx, s, move{action: activity, says: kit.Done, change: func(p *phone) error { return p.logActivity(activity) }})
}

func (b *brain) markMedication(ctx context.Context, s *voqalize.Session, dose MarkMedication) (string, error) {
	return b.show(ctx, s, move{action: dose, says: kit.Done, aimed: true, change: func(p *phone) error { return p.tick(dose) }})
}

func (b *brain) showGlucose(ctx context.Context, s *voqalize.Session, chart ShowGlucose) (string, error) {
	return b.show(ctx, s, move{action: chart, says: kit.Shown})
}

func (b *brain) playVideo(ctx context.Context, s *voqalize.Session, play PlayVideo) (string, error) {
	return b.show(ctx, s, move{action: play, says: kit.Shown, change: func(p *phone) error {
		p.video = &video{id: play.VideoID, playing: true}
		return nil
	}})
}

func (b *brain) pauseVideo(ctx context.Context, s *voqalize.Session, _ struct{}) (string, error) {
	return b.show(ctx, s, move{action: PauseVideo{}, says: kit.Done, change: func(p *phone) error { return p.setPlaying(false) }})
}

func (b *brain) resumeVideo(ctx context.Context, s *voqalize.Session, _ struct{}) (string, error) {
	return b.show(ctx, s, move{action: ResumeVideo{}, says: kit.Done, change: func(p *phone) error { return p.setPlaying(true) }})
}

func (b *brain) setCommitment(ctx context.Context, s *voqalize.Session, commitment SetCommitment) (string, error) {
	return b.show(ctx, s, move{action: commitment, says: kit.Done, change: func(p *phone) error {
		p.commitment = kit.Dict{{"text", commitment.Text}, {"when", commitment.When}}
		return nil
	}})
}

func (b *brain) flagForCareTeam(ctx context.Context, s *voqalize.Session, flag FlagForCareTeam) (string, error) {
	return b.show(ctx, s, move{action: flag, says: kit.Done, change: func(p *phone) error {
		p.flagged = append(p.flagged, flag.Topic)
		return nil
	}})
}

func (b *brain) showSensorRenewal(ctx context.Context, s *voqalize.Session, _ struct{}) (string, error) {
	return b.show(ctx, s, move{action: ShowSensorRenewal{}, says: kit.Shown, change: func(p *phone) error {
		if p.sensor != ordered {
			p.sensor = offered
		}
		return nil
	}})
}

// confirmSensorOrder sends the order again when there is one already, as Python's does.
func (b *brain) confirmSensorOrder(ctx context.Context, s *voqalize.Session, _ struct{}) (string, error) {
	return b.show(ctx, s, move{action: ConfirmSensorOrder{}, says: kit.Done, aimed: true, change: func(p *phone) error {
		p.sensor = ordered
		return nil
	}})
}

func (b *brain) showSummary(ctx context.Context, s *voqalize.Session, summary ShowSummary) (string, error) {
	return b.show(ctx, s, move{action: summary, says: kit.Thanks, aimed: true, change: func(p *phone) error {
		p.summary = true
		return nil
	}})
}

func (b *brain) highlight(ctx context.Context, s *voqalize.Session, target Highlight) (string, error) {
	return b.show(ctx, s, move{action: target, says: kit.Shown, aimed: true})
}

// SwitchLanguage is what switch_language takes. It moves the call, not the screen.
type SwitchLanguage struct {
	Language LanguageName `json:"language" jsonschema:"Target language."`
}

// switchLanguage moves the recognizer and the voice in one request, so the call is never
// half in each language. It does not wait for the answer: a refusal is logged, and the call
// goes on in the language it was in.
func (b *brain) switchLanguage(ctx context.Context, s *voqalize.Session, to SwitchLanguage) (string, error) {
	slog.InfoContext(ctx, "sugar: switch language", "to", to.Language)
	b.mu.Lock()
	defer b.mu.Unlock()
	b.language = to.Language
	if err := kit.ConfigureSoon(ctx, s, to.Language.config()); err != nil {
		return "", err
	}
	return "ok", nil
}
