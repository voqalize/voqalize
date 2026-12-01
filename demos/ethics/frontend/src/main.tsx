import "@fontsource-variable/instrument-sans/index.css";
import "@fontsource-variable/newsreader/index.css";
import "@fontsource-variable/newsreader/wght-italic.css";
import "@fontsource-variable/noto-sans-devanagari/index.css";
import "@fontsource-variable/jetbrains-mono/index.css";
import "./styles/tokens.css";
import "./styles/shell.css";
import "./styles/voice.css";
import "./styles/room.css";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { useIntake } from "./intake/store";

// A page load never resumes a call, so it never resumes a half-told report either: the room starts afresh.
useIntake.getState().reset();

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
