// SHARED, FROZEN. Copy this file byte-for-byte into your direction as ./timeline.js.
// The verifier checks its SHA-256 against shared/timeline.js. Do not edit your copy.
//
// The scripted look-dev sequence: what Doom's brain would send during the first
// ~80 seconds of a session. Each entry is { t: seconds from play(), beat?: id, ...action }.
// `action` names and fields follow CONTRACT.md section 3 exactly.

export const CHAPTERS = [
  { id: "origin",     title: "The Village",     line: "A mountain village at the edge of a forgotten kingdom.", parts: ["village", "mountains"] },
  { id: "scar",       title: "The Machine",     line: "A machine built to reach beyond death. It failed.",     parts: ["machine", "flare"] },
  { id: "mask",       title: "The Mask",        line: "Forged in a monastery, sealed while still hot.",        parts: ["mask", "forge"] },
  { id: "latveria",   title: "The Kingdom",     line: "A throne taken, a nation remade in iron.",              parts: ["castle", "gate"] },
  { id: "rival",      title: "The Rival",       line: "One mind Doom will not name.",                          parts: ["doom", "rival"] },
  { id: "multiverse", title: "The Multiverse",  line: "Every world. Every Doom. One will rule.",               parts: ["ring", "worlds"] },
];

export const MAP_MARKERS = [
  { id: "castle", label: "Castle Doom" },
  { id: "capital", label: "Doomstadt" },
  { id: "border", label: "Southern border" },
];

export const QUESTIONS = [
  { id: "q1", text: "Which metal is the shield of the First Avenger made of?", seconds: 15 },
];

export const BEATS = ["summons", "address", "chronicle", "interrupt", "focus", "refuse", "map", "trial", "wrong"];

export const TIMELINE = [
  { t: 0,    beat: "summons",   action: "enter_scene", scene: "summons" },
  { t: 0.2,                     action: "mood", anger: 0.2, amusement: 0, respect: 0 },
  { t: 1.0,                     action: "caption", speaker: "doom", text: "Approach." },

  { t: 7.0,  beat: "address",   action: "enter_scene", scene: "throne" },
  { t: 7.1,                     action: "camera", shot: "close", seconds: 2.4 },
  { t: 9.5,                     action: "caption", speaker: "doom", text: "Approach, petitioner. The Chronicle of Doom lies open." },
  { t: 13.5,                    action: "caption", speaker: "player", text: "Tell me of your birth." },
  { t: 15.0,                    action: "caption", speaker: "doom", text: "Then hear it, petitioner." },

  { t: 19.0, beat: "chronicle", action: "enter_scene", scene: "chronicle" },
  { t: 19.1,                    action: "camera", shot: "table", seconds: 2.0 },
  { t: 20.5,                    action: "show_chapter", chapter_id: "origin" },
  { t: 21.0,                    action: "caption", speaker: "doom", text: "Doom was born in a mountain village, at the edge of a kingdom the world forgot." },

  { t: 28.0,                    action: "caption", speaker: "player", text: "Skip ahead. How did you get the scar?" },
  { t: 29.5, beat: "interrupt", action: "show_chapter", chapter_id: "scar" },
  { t: 29.6,                    action: "caption", speaker: "doom", text: "Impatient. Very well." },

  { t: 34.0, beat: "focus",     action: "focus", part_id: "machine" },
  { t: 34.1,                    action: "caption", speaker: "doom", text: "Observe the machine that failed me." },
  { t: 39.0,                    action: "focus", part_id: null },

  { t: 40.0,                    action: "caption", speaker: "player", text: "Show me Reed Richards." },
  { t: 41.5, beat: "refuse",    action: "refuse", request: "Show Reed Richards", reason: "Doom will not give that man the screen." },
  { t: 41.6,                    action: "mood", anger: 0.6, amusement: 0, respect: 0 },
  { t: 41.7,                    action: "caption", speaker: "doom", text: "Doom will not give that man the screen." },

  { t: 47.0,                    action: "caption", speaker: "player", text: "Fine. Show me your country." },
  { t: 48.5, beat: "map",       action: "map", view: "latveria" },
  { t: 48.6,                    action: "mood", anger: 0.2, amusement: 0.3, respect: 0 },
  { t: 48.7,                    action: "caption", speaker: "doom", text: "Latveria. Every stone of it answers to Doom." },
  { t: 56.0,                    action: "map", view: "off" },

  { t: 57.0,                    action: "caption", speaker: "doom", text: "Enough history. Now you will prove your worth." },
  { t: 59.0, beat: "trial",     action: "enter_scene", scene: "trial" },
  { t: 59.1,                    action: "mood", anger: 0.5, amusement: 0, respect: 0 },
  { t: 60.5,                    action: "ask_question", question_id: "q1", text: "Which metal is the shield of the First Avenger made of?", seconds: 15 },

  { t: 66.0,                    action: "caption", speaker: "player", text: "Adamantium?" },
  { t: 67.5, beat: "wrong",     action: "judge_answer", question_id: "q1", verdict: "wrong", doombot_step: 1 },
  { t: 67.6,                    action: "mood", anger: 0.8, amusement: 0.4, respect: 0 },
  { t: 67.7,                    action: "caption", speaker: "doom", text: "Wrong. It is vibranium. My Doombot takes a step." },
  { t: 76.0,                    action: "end" },
];

export const DURATION = 76.0;
