// Generated from doom/frontend/src/stage/scene.json by `voqalize stage gen`. Do not edit — regenerate with:
//   voqalize stage gen doom/frontend/src/stage/scene.json --py doom/backend/stage_gen.py --ts doom/frontend/src/stage/scene.gen.ts
import { defineScene } from "@voqalize/stage";

/** The moves of doom, from its Stage Spec. */
export const scene = defineScene({
  "stage": 1,
  "id": "doom",
  "moves": [
    {
      "id": "doom.chapter",
      "verb": "chapter",
      "class": "look",
      "args": [
        {
          "name": "chapter",
          "enum": [
            "origin",
            "scar",
            "mask",
            "latveria",
            "rival",
            "multiverse"
          ]
        }
      ]
    },
    {
      "id": "doom.focus",
      "verb": "focus",
      "class": "look",
      "args": [
        {
          "name": "part"
        }
      ]
    },
    {
      "id": "doom.map",
      "verb": "map",
      "class": "look",
      "args": [
        {
          "name": "view",
          "enum": [
            "latveria",
            "off"
          ]
        }
      ]
    },
    {
      "id": "doom.camera",
      "verb": "camera",
      "class": "look",
      "args": [
        {
          "name": "shot",
          "enum": [
            "wide",
            "close",
            "table",
            "orbit"
          ]
        }
      ]
    },
    {
      "id": "doom.mood",
      "verb": "mood",
      "class": "look",
      "args": [
        {
          "name": "tone",
          "enum": [
            "calm",
            "amused",
            "wrath",
            "respect"
          ]
        }
      ]
    },
    {
      "id": "doom.refuse",
      "verb": "refuse",
      "class": "look",
      "args": [
        {
          "name": "request"
        }
      ]
    }
  ]
});

export const SPEC_SHA256 = "f54c22f59055321f07469f0f6b68c190ab116be3ec73553bf6eac849d344ad32";
