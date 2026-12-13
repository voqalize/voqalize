/** The extension's microphone grant (`grant.html`), asked for once. */

import { startGrant } from "@voqalize/stage/extension";

startGrant(
  {
    en: {
      asking: "Chrome will ask to use the microphone for Emily. Choose “Allow”.",
      tab: "So Emily can hear you, Chrome will ask to use the microphone. Choose “Allow”; this tab closes by itself.",
      granted: "Done: Emily can hear you now.",
      refused: "Without the microphone Emily can't hear you.",
      again: "Allow microphone",
    },
  },
  "en",
);
