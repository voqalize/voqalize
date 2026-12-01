import { Suspense, lazy, useEffect, useRef } from "react";
import { BrowserRouter, Outlet, Route, Routes, useLocation, useNavigate } from "react-router-dom";
import { Footer } from "./components/Footer";
import { Header } from "./components/Header";
import { useIntake } from "./intake/store";
import { CaseReport } from "./pages/CaseReport";
import { Cases } from "./pages/Cases";
import { Contact } from "./pages/Contact";
import { SpeakUp } from "./pages/SpeakUp";
import { announce, bindRouter, runByHand, sendEvent } from "./stage/host";
import "./stage/performers";
import { useFakeCall } from "./voice/fake";
import { VoiceDock } from "./voice/VoiceDock";

const DebugConsole = lazy(() => import("./voice/DebugConsole").then((m) => ({ default: m.DebugConsole })));
const BASENAME = import.meta.env.BASE_URL.replace(/\/$/, "");

export const debugMode = () => {
  try {
    return new URLSearchParams(window.location.search).has("debug") || sessionStorage.getItem("ethics-debug") === "1";
  } catch {
    return false;
  }
};

/** The page's name for `screen.viewed` (CONTRACT.md events). */
export function pageOf(path: string): string {
  if (path.startsWith("/speak-up")) return "speakup";
  if (path === "/cases" || path === "/cases/") return "cases";
  if (path.startsWith("/cases/")) return "case";
  return "contact";
}

function Shell() {
  const navigate = useNavigate();
  const location = useLocation();
  const path = useRef(location.pathname);
  path.current = location.pathname;
  useEffect(() => bindRouter((to) => navigate(to), () => path.current), [navigate]);
  useEffect(() => {
    announce();
    sendEvent("screen.viewed", { path: location.pathname + location.search, page: pageOf(location.pathname) });
  }, [location.pathname, location.search]);
  if (new URLSearchParams(location.search).has("debug")) {
    try {
      sessionStorage.setItem("ethics-debug", "1");
    } catch {
      /* storage unavailable */
    }
  }
  const debug = debugMode();
  useEffect(() => {
    if (!debug) return;
    // For the screenshot script and hand testing: the same runtime the call uses.
    (window as unknown as { __ethics?: unknown }).__ethics = {
      run: runByHand,
      intake: useIntake,
      fake: (on: boolean, state?: string) => useFakeCall.setState({ on, ...(state ? { state: state as never } : {}) }),
      navigate,
    };
  }, [debug, navigate]);
  useEffect(() => {
    window.scrollTo(0, 0);
  }, [location.pathname]);
  const room = location.pathname.startsWith("/speak-up");
  return (
    <>
      <Header />
      <main id="main" className={room ? "is-room" : undefined}>
        <Outlet />
      </main>
      <Footer />
      <VoiceDock />
      {debug ? (
        <Suspense fallback={null}>
          <DebugConsole />
        </Suspense>
      ) : null}
    </>
  );
}

export function App() {
  return (
    <BrowserRouter basename={BASENAME}>
      <Routes>
        <Route element={<Shell />}>
          <Route index element={<Contact />} />
          <Route path="speak-up" element={<SpeakUp />} />
          <Route path="cases" element={<Cases />} />
          <Route path="cases/case" element={<CaseReport />} />
          <Route path="cases/:ref" element={<CaseReport />} />
          <Route path="*" element={<Contact />} />
        </Route>
      </Routes>
    </BrowserRouter>
  );
}
