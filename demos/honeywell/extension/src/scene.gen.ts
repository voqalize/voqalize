// Generated from honeywell/scene.json by `voqalize stage gen`. Do not edit — regenerate with:
//   voqalize stage gen honeywell/scene.json --py honeywell/backend/stage_gen.py --ts honeywell/extension/src/scene.gen.ts
import { defineScene } from "@voqalize/stage";

/** The moves of honeywell, from its Stage Spec. */
export const scene = defineScene({
  "stage": 1,
  "id": "honeywell",
  "moves": [
    {
      "id": "core.show",
      "verb": "show",
      "class": "look",
      "args": [
        {
          "name": "target"
        }
      ]
    },
    {
      "id": "honeywell.navigate",
      "class": "navigate",
      "args": [
        {
          "name": "path"
        }
      ]
    },
    {
      "id": "honeywell.play_video",
      "class": "look",
      "args": [
        {
          "name": "video",
          "optional": true
        },
        {
          "name": "start",
          "type": "integer",
          "optional": true
        }
      ]
    },
    {
      "id": "honeywell.find_partner",
      "class": "navigate",
      "args": [
        {
          "name": "area"
        },
        {
          "name": "brand",
          "optional": true
        },
        {
          "name": "place"
        },
        {
          "name": "country",
          "optional": true
        },
        {
          "name": "radius",
          "type": "integer",
          "optional": true
        }
      ]
    }
  ],
  "slices": [
    {
      "id": "page",
      "fields": [
        {
          "name": "url",
          "optional": true
        },
        {
          "name": "path"
        },
        {
          "name": "title",
          "optional": true
        },
        {
          "name": "headings",
          "type": "array",
          "optional": true
        },
        {
          "name": "videos",
          "type": "array",
          "optional": true
        }
      ]
    }
  ],
  "events": [
    {
      "id": "page.changed",
      "slice": "page",
      "op": "set"
    }
  ]
});

export const SPEC_SHA256 = "4de55f6323c21db4388454cf5ad92c83a84add18fc9eb9b609fc12f21a79b16b";
