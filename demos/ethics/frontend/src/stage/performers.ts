/**
 * Every move in scene.json, one performer each, registered once for the
 * page's life (CONTRACT.md "Brain → page"). Each one opens the step it touches
 * (the room and the workspace first, if needed, with the track the move
 * implies), brings the whole step into view (X1, `c.scrollTo` is `showWhole`),
 * rings before it changes anything, calls the same store function a click
 * calls, refuses with the ids the page offers instead of guessing, and returns
 * one short line for the agent.
 *
 * None of them presses Submit, and none fills the reporter's name, email or
 * phone: those are the visitor's alone.
 */
import type { MoveContext, Performers } from "@voqalize/stage";
import { searchUnits, unitByCode } from "../data/company";
import { type Track, CATEGORIES, FIELDS, TRACKS, allStepsOf, categoryOf, issueLabel, optionLabel, stepOfField, teamLabel, trackForStep, DECLINE } from "../intake/graph";
import { fileNote } from "../intake/report";
import { fieldShown, missingRequired, openFields, priorityOf, readyForReview, routingOf } from "../intake/rules";
import { type PersonKind, type WhenValue, personLabel, stepsNow, useIntake } from "../intake/store";
import { currentPath, goTo, moves, thing, waitFor } from "./host";
import { scene } from "./scene.gen";

export type Spec = typeof scene.spec;

const ROOM = "/speak-up";
/** How long the room takes to open the workspace (room.css, `--room-shift`). */
const SHIFT_MS = 640;
const sleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms));

/** Scroll the whole group into view (X1), then ring it. Nothing to ring is not an error: the change still happens. */
async function show(c: MoveContext, target: Element | null | undefined, label: string): Promise<void> {
  if (!target) return;
  await c.scrollTo(target);
  await c.ring(target, label);
}

/** On the room, with a workspace open for `track` (or the one the move implies). */
async function openRoom(c: MoveContext, track?: Track): Promise<void> {
  if (currentPath() !== ROOM) {
    const link = thing("nav:speakup");
    if (link) await c.ring(link, "Speak-Up");
    await goTo(ROOM);
  }
  if (!track) return;
  const s = useIntake.getState();
  if (s.track) return;
  s.begin(track);
  // Let the call move to the rail before ringing inside the workspace.
  await sleep(SHIFT_MS);
}

/** The step a field lives in, opened; refused when the open track does not show it now. */
async function openFieldStep(c: MoveContext, arg: string, field: string): Promise<Element | null> {
  if (!FIELDS[field]) c.refuse(arg, `there is no field ${field}`, stepsNow().length ? stepsNow() : Object.keys(FIELDS));
  const step = stepOfField(field);
  const implied = trackForStep(field);
  await openRoom(c, implied ?? "ethics");
  const s = useIntake.getState();
  const track = s.track!;
  if (!allStepsOf(track).includes(step)) c.refuse(arg, `the ${TRACKS[track].label.toLowerCase()} track has no ${field}; switch track with intake.begin first`, stepsNow());
  const cat = CATEGORIES.find((x) => x.questions.includes(step));
  if (cat && s.answers.category !== cat.id) c.refuse(arg, `${field} belongs to the ${cat.short.toLowerCase()} questions; set the category ${cat.id} first`, stepsNow());
  if (!stepsNow().includes(step) || !fieldShown(field, track, s.answers)) c.refuse(arg, `${field} is not asked with the answers so far`, stepsNow());
  useIntake.getState().openStep(step);
  return waitFor(() => thing(`step:${step}`), 900);
}

/** One option id, refused with the field's ids. */
function optionOr(c: MoveContext, field: string, id: string): string {
  const opts = [...FIELDS[field]!.options.map((o) => o.id), DECLINE.id];
  const hit = opts.find((o) => o === id.trim()) ?? opts.find((o) => o.toLowerCase() === id.trim().toLowerCase());
  return hit ?? c.refuse("options", `${id} is not an option of ${field}`, opts);
}

const unitOr = (c: MoveContext, arg: string, code: string) => {
  const u = unitByCode(code);
  if (u) return u;
  const near = searchUnits(code.replace(/[-_]/g, " "), undefined, 8);
  return c.refuse(arg, `there is no unit ${code}`, (near.length ? near : searchUnits("", ["corporate", "factory", "warehouse", "ecom"], 8)).map((x) => x.code));
};

const DATE = /^\d{4}-(0[1-9]|1[0-2])(-(0[1-9]|[12]\d|3[01]))?$/;

/** What is still open, for the agent's next question. */
function nextLine(): string {
  const s = useIntake.getState();
  if (!s.track) return "";
  const missing = missingRequired(s.track, s.answers);
  const open = openFields(s.track, s.answers);
  if (TRACKS[s.track].steps.includes("review")) {
    return missing.length ? `; still needed: ${missing.join(", ")}` : `; every required step is answered${open.length ? ` (optional left: ${open.join(", ")})` : ""}, review can open`;
  }
  return open.length ? `; optional left: ${open.join(", ")}` : "; ready for intake.noted";
}

export function performers(): Performers<Spec> {
  return {
    "site.go": async ({ page }, c) => {
      const to = page === "contact" ? "/" : ROOM;
      const link = thing(`nav:${page}`);
      if (link && currentPath() !== to) await c.ring(link, page === "contact" ? "Contact" : "Speak up");
      await goTo(to);
      return page === "contact" ? "on the contact page" : "in the Speak-Up room";
    },

    "intake.show": async ({ target }, c) => {
      const s = useIntake.getState();
      const id = target.trim();
      const steps = stepsNow();
      const named = ["review", "submit", "reference", "pin", "danger", "noted", "call"];
      let el: Element | null = null;
      let label = id;
      if (named.includes(id)) el = thing(id);
      else if (steps.includes(stepOfField(id))) {
        const step = stepOfField(id);
        el = s.step === step ? (document.querySelector(`[data-field="${CSS.escape(id)}"]`) ?? thing(`step:${step}`)) : thing(`rail:${step}`);
        label = FIELDS[id]?.label ?? id;
      } else if (categoryOf(id)) {
        el = thing(`category:${id}`);
        label = categoryOf(id)!.label;
      }
      if (!el) {
        const offered = [...steps, ...named.filter((n) => thing(n))];
        c.refuse("target", `${id} is not on the screen now`, offered);
      }
      await show(c, el, label);
      return `showing ${label}`;
    },

    "intake.begin": async ({ track }, c) => {
      if (!TRACKS[track as Track]) c.refuse("track", `${track} is not a track`, Object.keys(TRACKS));
      await openRoom(c);
      const before = useIntake.getState();
      const opening = !before.track;
      await show(c, thing("call"), TRACKS[track as Track].label);
      useIntake.getState().begin(track as Track);
      if (opening) await sleep(SHIFT_MS);
      const s = useIntake.getState();
      c.done(`${TRACKS[track as Track].label} workspace open on ${s.step}; steps: ${stepsNow().join(", ")}${track === "danger" ? "; the call-112 banner is shown" : ""}`);
      c.after(async () => {
        if (track === "danger") await show(c, thing("danger"), "Call 112 if anyone is in danger");
        else await show(c, thing(`step:${s.step}`), FIELDS[s.step ?? ""]?.label ?? "");
      });
      return null;
    },

    "intake.step": async ({ step }, c) => {
      if (!useIntake.getState().track) c.refuse("step", "no workspace is open; start one with intake.begin", Object.keys(TRACKS));
      const steps = stepsNow();
      const id = stepOfField(step.trim());
      if (!steps.includes(id)) c.refuse("step", `${step} is not a step of this report now`, steps);
      useIntake.getState().openStep(id);
      const panel = await waitFor(() => thing(`step:${id}`), 900);
      await show(c, panel, FIELDS[id]?.label ?? id);
      return `step ${id} open (${FIELDS[id]?.label ?? id})`;
    },

    "intake.category": async ({ category, issue_types }, c) => {
      const cat = categoryOf(category) ?? c.refuse("category", `${category} is not a category`, CATEGORIES.map((x) => x.id));
      const types = (issue_types ?? []).map((t) => (cat.issue_types.includes(t) ? t : c.refuse("issue_types", `${t} is not an issue type of ${cat.id}`, cat.issue_types)));
      const panel = await openFieldStep(c, "category", "category");
      await c.scrollTo(panel ?? document.body);
      const card = await waitFor(() => thing(`category:${cat.id}`), 600);
      if (card) await c.ring(card, cat.label);
      useIntake.getState().setCategory(cat.id, types.length ? types : undefined);
      const now = (useIntake.getState().answers.issue_types as string[] | undefined) ?? [];
      c.done(`category ${cat.label}${now.length ? ` (${now.map(issueLabel).join(", ")})` : ""}; its questions: ${cat.questions.join(", ")}${nextLine()}`);
      c.after(async () => {
        const chips = (await waitFor(() => now.map((t) => thing(`issue:${t}`)).filter((x): x is Element => !!x), 600)) ?? [];
        if (chips.length && cat.issue_types.length > 1) {
          await c.scrollTo(chips[0]!);
          await c.ring(chips, now.map(issueLabel).join(", "));
        }
      });
      return null;
    },

    "intake.choose": async ({ field, options }, c) => {
      // "No one else" on the People step (CONTRACT: intake.choose people none).
      if (field === "people") {
        if (!options.map(String).includes("none")) c.refuse("options", "people takes only none (no one else); add people with intake.person", ["none"]);
        const panel = await openFieldStep(c, "kind", "people");
        await c.scrollTo(panel ?? document.body);
        const none = await waitFor(() => thing("option:people:none"), 600);
        if (none) await c.ring(none, "No one else");
        useIntake.getState().setPeopleNone(true);
        return `People: no one else${nextLine()}`;
      }
      const f = FIELDS[field];
      if (!f || (f.step !== "choice" && f.step !== "multi")) {
        const choices = stepsNow().filter((s) => FIELDS[s]?.step === "choice" || FIELDS[s]?.step === "multi");
        c.refuse("field", `${field} is not a choice field`, choices);
      }
      const ids = [...new Set(options.map((o) => optionOr(c, field, String(o))))];
      if (!ids.length) c.refuse("options", "name at least one option", f!.options.map((o) => o.id));
      if (f!.step === "choice" && ids.length > 1) c.refuse("options", `${field} takes one option`, f!.options.map((o) => o.id));
      const panel = await openFieldStep(c, "field", field);
      await c.scrollTo(panel ?? document.body);
      const els = (await waitFor(() => ids.map((o) => thing(`option:${field}:${o}`)).filter((x): x is Element => !!x), 600)) ?? [];
      if (els.length) await c.ring(els, ids.map((o) => optionLabel(field, o)).join(", "));
      useIntake.getState().setAnswer(field, f!.step === "multi" ? ids : ids[0]);
      return `${f!.label}: ${ids.map((o) => optionLabel(field, o)).join(", ")}${nextLine()}`;
    },

    "intake.text": async ({ field, text, mode }, c) => {
      // Evidence that exists but is not uploaded: the Evidence step's note.
      if (field === "evidence_note") {
        if (!text.trim()) c.refuse("text", "the text is empty");
        await openFieldStep(c, "field", "evidence");
        const input = await waitFor(() => document.querySelector('[data-field="evidence_described"]'), 700);
        await show(c, input, "Evidence you can't upload");
        const was = useIntake.getState().evidenceNote.trim();
        useIntake.getState().setEvidenceNote(mode === "append" && was ? `${was}${/[.!?]$/.test(was) ? "" : "."} ${text.trim()}` : text.trim());
        return `Evidence described${nextLine()}`;
      }
      const f = FIELDS[field];
      if (!f || f.step !== "text") c.refuse("field", `${field} is not a text field`, stepsNow().filter((s) => FIELDS[s]?.step === "text"));
      if (!text.trim()) c.refuse("text", "the text is empty");
      await openFieldStep(c, "field", field);
      const input = await waitFor(() => document.querySelector(`[data-field="${CSS.escape(field)}"]`), 700);
      await show(c, input, f!.label);
      const was = (useIntake.getState().answers[field] as string | undefined) ?? "";
      const next = mode === "append" && was.trim() ? `${was.trim()}${/[.!?]$/.test(was.trim()) ? "" : "."} ${text.trim()}` : text.trim();
      useIntake.getState().setAnswer(field, next);
      return `${f!.label} ${mode === "append" && was.trim() ? "added to" : "written"}${nextLine()}`;
    },

    "intake.number": async ({ field, value, approx }, c) => {
      const f = FIELDS[field];
      if (!f || (f.step !== "amount" && f.step !== "number")) c.refuse("field", `${field} is not a number field`, stepsNow().filter((s) => FIELDS[s]?.step === "amount" || FIELDS[s]?.step === "number"));
      if (!Number.isFinite(value) || value < 0) c.refuse("value", "a whole number, zero or more");
      await openFieldStep(c, "field", field);
      const input = await waitFor(() => document.querySelector(`[data-field="${CSS.escape(field)}"]`), 700);
      await show(c, input, f!.label);
      useIntake.getState().setApprox(field, approx ?? true);
      useIntake.getState().setAnswer(field, Math.round(value));
      return `${f!.label}: ${approx === false ? "" : "about "}${f!.step === "amount" ? `₹${Math.round(value)}` : Math.round(value)}${nextLine()}`;
    },

    "intake.when": async ({ kind, start, end, note }, c) => {
      for (const [arg, v] of [["start", start], ["end", end]] as const) if (v && !DATE.test(v)) c.refuse(arg, `${v} is not YYYY-MM-DD or YYYY-MM`);
      if (kind === "period" && !start) c.refuse("start", "a period needs its start");
      if (kind === "date" && !start) c.refuse("start", "a date needs the date (or a month)");
      const panel = await openFieldStep(c, "kind", "when");
      const seg = await waitFor(() => thing(`option:when:${kind}`), 600);
      await show(c, seg ?? panel, FIELDS.when!.label);
      const w: WhenValue = { kind };
      if (start) w.start = start;
      if (end && kind === "period") w.end = end;
      if (note?.trim()) w.note = note.trim();
      useIntake.getState().setAnswer("when", w);
      return `when: ${kind}${start ? ` from ${start}` : ""}${w.end ? ` to ${w.end}` : ""}${nextLine()}`;
    },

    "intake.where": async ({ unit_code, field, city, pin, note }, c) => {
      const target = field ?? "where";
      if (!["where", "store", "hr_unit"].includes(target)) c.refuse("field", `${target} is not a place field`, ["where", "store", "hr_unit"]);
      const unit = unit_code ? unitOr(c, "unit_code", unit_code) : undefined;
      if (pin && !/^\d{6}$/.test(pin.trim())) c.refuse("pin", "a PIN code has six digits");
      if (!unit && !city?.trim() && !note?.trim()) c.refuse("unit_code", "name a unit, or a city or a note", searchUnits("", ["corporate", "factory", "warehouse", "ecom"], 8).map((u) => u.code));
      const panel = await openFieldStep(c, "field", target);
      await show(c, panel, unit ? `${unit.name}, ${unit.city}` : (city ?? note ?? ""));
      useIntake.getState().setAnswer(target, {
        ...(unit ? { unit_code: unit.code, city: unit.city, state: unit.state, pin: unit.pin } : {}),
        ...(city?.trim() && !unit ? { city: city.trim() } : {}),
        ...(pin?.trim() && !unit ? { pin: pin.trim() } : {}),
        ...(note?.trim() ? { note: note.trim() } : {}),
      });
      c.done(`${FIELDS[target]!.label}: ${unit ? `${unit.code} ${unit.name}, ${unit.city}` : (city ?? "")}${note ? `; ${note}` : ""}${nextLine()}`);
      c.after(async () => {
        const chosen = await waitFor(() => thing(`place:${target}`), 600);
        if (chosen) await c.ring(chosen, unit ? unit.name : (city ?? note ?? ""));
      });
      return null;
    },

    "intake.person": async ({ kind, role, name, unit_code, note }, c) => {
      if (!["subject", "witness", "affected"].includes(kind)) c.refuse("kind", `${kind} is not a kind of person`, ["subject", "witness", "affected"]);
      if (!role.trim()) c.refuse("role", "say their role, for example line supervisor");
      const unit = unit_code ? unitOr(c, "unit_code", unit_code) : undefined;
      const panel = await openFieldStep(c, "kind", "people");
      await c.scrollTo(panel ?? document.body);
      const p = useIntake.getState().upsertPerson({ kind: kind as PersonKind, role: role.trim(), name: name?.trim() || undefined, unit_code: unit?.code, note: note?.trim() || undefined });
      const people = (useIntake.getState().answers.people as { id: string }[] | undefined) ?? [];
      const i = people.findIndex((x) => x.id === p.id);
      c.done(`${personLabel(p)} on the people list (${people.length} in all)${nextLine()}`);
      c.after(async () => {
        const card = await waitFor(() => thing(`person:${i}`), 600);
        await show(c, card, personLabel(p));
      });
      return null;
    },

    "intake.anonymity": async ({ mode }, c) => {
      if (!["named", "confidential", "anonymous"].includes(mode)) c.refuse("mode", `${mode} is not a choice`, ["named", "confidential", "anonymous"]);
      const panel = await openFieldStep(c, "mode", "anonymity");
      await c.scrollTo(panel ?? document.body);
      const card = await waitFor(() => thing(`anonymity:${mode}`), 600);
      if (card) await c.ring(card, optionLabel("anonymity", mode));
      useIntake.getState().setAnonymity(mode);
      return `${optionLabel("anonymity", mode)}${mode === "anonymous" ? "; never ask for their name or contact" : "; the visitor types their own name and contact (never ask them to say it)"}${nextLine()}`;
    },

    "intake.review": async (args, c) => {
      const s = useIntake.getState();
      if (s.track !== "ethics" && s.track !== "danger") c.refuse("title", s.track ? `the ${s.track} track ends with intake.noted, not a review` : "no report is open; start one with intake.begin", ["ethics", "danger"]);
      if (s.filed) c.refuse("title", `already submitted as ${s.filed.ref}`);
      if (!args.title.trim() || !args.summary.trim()) c.refuse(args.title.trim() ? "summary" : "title", "write the title and the summary");
      useIntake.getState().setReview({
        title: args.title.trim(),
        summary: args.summary.trim(),
        timeline: args.timeline ?? [],
        statements: args.statements ?? [],
        triage: args.triage ?? [],
        next_steps: args.next_steps ?? [],
        questions: args.questions ?? [],
      });
      useIntake.getState().openStep("review");
      const panel = await waitFor(() => thing("review"), 900);
      await show(c, panel, "Your report");
      const now = useIntake.getState();
      const p = priorityOf(now.track!, now.answers);
      const r = routingOf(now.track!, now.answers);
      const missing = missingRequired(now.track!, now.answers);
      c.done(
        `review written; priority ${p.priority ?? "not set"}; routed to ${r.routing.map(teamLabel).join(", ") || "the Ethics Committee"}; ${
          readyForReview(now.track!, now.answers) ? "ask them to check it and press Submit when they are happy (never press it)" : `Submit stays off until these are answered: ${missing.join(", ")}`
        }`,
      );
      c.after(async () => {
        if (!readyForReview(now.track!, now.answers)) return;
        const submit = await waitFor(() => thing("submit"), 600);
        if (submit) await show(c, submit, "Press Submit when ready");
      });
      return null;
    },

    "intake.noted": async ({ summary, order_ref }, c) => {
      const s = useIntake.getState();
      if (s.track !== "service" && s.track !== "hr") c.refuse("summary", s.track ? "a genuine concern ends with intake.review and the visitor's Submit" : "no note is open; start one with intake.begin service or hr", ["service", "hr"]);
      if (s.filed) return `already noted as ${s.filed.ref}`;
      if (order_ref && !/^SUT-?\w+/i.test(order_ref.trim())) c.refuse("order_ref", "an order number starts with SUT");
      useIntake.getState().openStep("noted");
      const filed = fileNote(summary, order_ref?.trim().toUpperCase());
      const card = await waitFor(() => thing("noted"), 900);
      await show(c, card, `Noted: ${filed.ref}`);
      return `noted as ${filed.ref} for ${s.track === "service" ? "customer care" : "HR"}; tell them the team will reach out, and close politely`;
    },
  };
}

scene.registerAll(moves, performers());
