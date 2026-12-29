"""Break the package on purpose, one change at a time, and see the named test fail.

    python3 go/brainkit/host/testdata/mutate.py [number ...]

Each change is made in a copy, never here. Go must be on PATH. A line that says
anything but CAUGHT is a gap in the tests, or a change that no longer applies.
"""
import concurrent.futures as cf, os, re, shutil, subprocess, sys, tempfile
SRC=os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
D=tempfile.mkdtemp(prefix="hostmut")+"/m"
env=dict(os.environ)
M=[('Drain ignores live calls (what http.Server.Shutdown does)', 'server.go', 'if !s.draining || len(s.calls) > 0 {', 'if !s.draining {', 'TestDrainWaitsForLiveCalls'),
('admit does not look at draining', 'server.go', '\tif s.draining {\n\t\treturn nil, "draining"', '\tif false {\n\t\treturn nil, "draining"', 'TestDrainWaitsForLiveCalls'),
('call counted only after its upgrade', 'server.go', '\ts.calls[c] = struct{}{}\n\treturn c, ""', '\treturn c, ""', 'TestDrainSeesACallStillUpgrading'),
('draining checked and call added in two locked steps', 'server.go', '\tc = newCall()\n', '\ts.mu.Unlock()\n\ttime.Sleep(time.Millisecond)\n\ts.mu.Lock()\n\tc = newCall()\n', 'TestAdmitRacingDrain'),
('MaxCalls checked and counted in two locked steps', 'server.go', '\tc = newCall()\n', '\ts.mu.Unlock()\n\ttime.Sleep(time.Millisecond)\n\ts.mu.Lock()\n\tc = newCall()\n', 'TestAdmitRacingAdmit'),
('MaxCalls off by one', 'server.go', 'b.active >= b.MaxCalls', 'b.active > b.MaxCalls', 'TestMaxCalls'),
("session's 1000 may win over 1012", 'call.go', '\t\tcase errRestart:\n\t\t\tcode = websocket.StatusServiceRestart', '\t\tcase errRestart:', 'TestForcedCallNeverCloses1000'),
('attach forgets a call forced while upgrading', 'call.go', '\tc.conn = conn\n\tif c.ended.Err() != nil {', '\tc.conn = conn\n\tif false {', 'TestDrainSeesACallStillUpgrading'),
('force waits for the hooks before the 1012', 'call.go', '\t\tgo c.close(websocket.StatusInternalError, "")\n\t}\n}\n\n// attach', '\t}\n}\n\n// attach', 'TestStuckHookDoesNotHoldDrain'),
('no limit on the close grace', 'server.go', '\tcase <-grace.C:', '\tcase <-(chan time.Time)(nil):', 'TestStuckHookDoesNotHoldDrain'),
('no close grace at all', 'server.go', 'time.NewTimer(s.cfg.CloseGrace)', 'time.NewTimer(0)', 'TestDrainDeadlineCloses1012'),
("New's ctx not tied to force", 'call.go', '\tcontext.AfterFunc(c.ended, cancel)', '\t_ = cancel', 'TestForceDuringNew'),
("New's ctx ends when New returns", 'call.go', '\tcontext.AfterFunc(c.ended, cancel)', '\tdefer cancel()', 'TestNewContextLastsTheCall'),
('place held until the peer answers the close', 'server.go', '\tif c.counted {\n', '\tif _, live := s.calls[c]; live && c.conn != nil && !c.answered {\n\t\tc.answered = true\n\t\treturn b.active\n\t}\n\tif c.counted {\n', 'TestSlowPeerDoesNotHoldAPlace'),
('no recover around New', 'call.go', '\t\tif p := recover(); p != nil {\n\t\t\tslog.ErrorContext(ctx, "host: New panicked"', '\t\tif p := any(nil); p != nil {\n\t\t\tslog.ErrorContext(ctx, "host: New panicked"', 'TestPanicsStayInTheirCall'),
('no recover around Routes', 'server.go', '\t\tif p := recover(); p != nil {\n\t\t\terr = fmt', '\t\tif p := any(nil); p != nil {\n\t\t\terr = fmt', 'TestNewRefuses'),
('route panic not logged by us', 'server.go', 'recoverRoutes(mux)', 'mux; _ = recoverRoutes', 'TestPanicsStayInTheirCall'),
('a missing key stops the server', 'server.go', '\tif len(brains) == 0 {', '\tif cfg.GeminiAPIKey == "" {\n\t\treturn nil, errors.New("key")\n\t}\n\tif len(brains) == 0 {', 'TestMissingKeyFailsOneCall'),
('clients built per call', 'deps.go', 'sync.OnceValues(func() (*genai.Client, error) {', '(func() (*genai.Client, error) {', 'TestDepsAreSharedAndUseTheBaseURLs'),
('Gemini client left on its v1 default', 'deps.go', ', APIVersion: geminiAPIVersion', '', 'TestDepsAreSharedAndUseTheBaseURLs'),
('Agents not enforced', 'call.go', 'ExpectAgent:     b.agents', 'ExpectAgent:     nil', 'TestCloseCodesMatchTheSDK'),
('failed call closes 1000, as the SDK', 'call.go', 'append(attrs, "err", err)...)\n\t\tc.close(websocket.StatusInternalError, "")', 'append(attrs, "err", err)...)\n\t\tc.close(websocket.StatusNormalClosure, "")', 'TestCloseCodesMatchTheSDK'),
('1011 for a failed New only, not a failed session', 'call.go', 'append(attrs, "err", err)...)\n\t\tc.close(websocket.StatusInternalError, "")', 'append(attrs, "err", err)...)\n\t\tif err.Error() == "inbound priority lane overflow at 32 — bug" {\n\t\t\tc.close(websocket.StatusNormalClosure, "")\n\t\t}\n\t\tc.close(websocket.StatusInternalError, "")', 'TestFailedSessionCloses1011'),
('missing key closes 1000', 'call.go', 'append(attrs, "err", err)...)\n\t\tc.close(websocket.StatusInternalError, "")', 'append(attrs, "err", err)...)\n\t\tc.close(websocket.StatusNormalClosure, "")', 'TestMissingKeyFailsOneCall'),
('clean end closes 1011', 'call.go', 'attrs...)\n\tc.close(websocket.StatusNormalClosure, "")', 'attrs...)\n\tc.close(websocket.StatusInternalError, "")', 'TestCloseCodesMatchTheSDK'),
('forced failure says 1011, not 1012', 'call.go', 'code == websocket.StatusNormalClosure || code == websocket.StatusInternalError', 'code == websocket.StatusNormalClosure', 'TestForcedCallNeverCloses1000'),
('forced refusal says 1012', 'call.go', '\tif code == websocket.StatusNormalClosure || code == websocket.StatusInternalError {', '\tif true {', 'TestForcedCallNeverCloses1000'),
('a hang-up is a failure', 'call.go', '\tif err != nil {\n\t\tslog.ErrorContext(ctx, "host: call failed"', '\tif err == nil {\n\t\terr = ch.readErr\n\t}\n\tif err != nil {\n\t\tslog.ErrorContext(ctx, "host: call failed"', 'TestHangUpEndsTheSession'),
('default read limit', 'call.go', '\tconn.SetReadLimit(readLimit)\n', '', 'TestCloseCodesMatchTheSDK'),
("agent_id missing from the call's lines", 'call.go', 'ctx = voqalize.WithSession(ctx, sessionID, id.AgentID) // for the lines below', '', 'TestLogLinesCarryTheCall'),
('damaged PEM block skipped silently', 'config.go', 'begun != len(keys) || begun == 0', 'begun == 0', 'TestConfigRefuses'),
('DrainTimeout not applied', 'main.go', 'context.WithTimeout(context.WithoutCancel(ctx), s.cfg.DrainTimeout)', 'context.WithCancel(context.WithoutCancel(ctx))', 'TestMainDrainTimeout'),
('second signal ignored', 'main.go', '\t\tcase <-signals:\n\t\t\tcancel()', '\t\tcase <-signals:', 'TestMainSecondSignalEndsAStuckProcess'),
('loopback http not opted in', 'deps.go', 'return append(opts, option.WithUnsafeAllowHTTP()), nil', 'return opts, nil', 'TestOpenAIBaseURL'),
('http allowed to any host', 'deps.go', 'u.Hostname() == "localhost" ||', 'true ||', 'TestOpenAIBaseURL'),
('rejected token closes 4001', 'call.go', 'StatusCode = 4000', 'StatusCode = 4001', 'TestCloseCodesMatchTheSDK'),
('cut does not end the session itself', 'keepalive.go', '\tcase <-c.ended.Done():\n\t\t// The', '\tcase <-(chan struct{})(nil):\n\t\t// The', 'TestSilentPeerDoesNotHoldDrain'),
('no pings', 'keepalive.go', '\t\tgo c.keepAlive()\n', '', 'TestSilentPeerIsDropped'),
('a late pong is let pass', 'keepalive.go', 'case late && !c.full.Load():', 'case late && false:', 'TestSilentPeerIsDropped'),
('dead peer keeps its place until the brain is done', 'call.go', '\t\ts.settle(b, c) // now, not once the brain has noticed\n', '', 'TestDeadPeerFreesItsPlaceAtOnce'),
('dead peer hears 1000', 'call.go', '\t\t\tcode = websocket.StatusInternalError', '\t\t\tcode = websocket.StatusNormalClosure', 'TestSilentPeerIsDropped'),
('no write limit', 'keepalive.go', 'context.WithTimeout(ctx, writeWithin)', 'context.WithCancel(ctx)', 'TestStuckPeerIsDropped'),
('a write that timed out is not a dead peer', 'keepalive.go', '\t\tc.dead(errNotTaken)\n\t}\n\treturn err', '\t}\n\treturn err', 'TestStuckPeerIsDropped'),
('a pong not taken is not a dead peer', 'keepalive.go', '\t\t\tc.dead(errNotTaken) //', '\t\t\t_ = errNotTaken //', 'TestPeerThatDoesNotTakeAPongIsDead'),
('a ping stuck behind a write is a dead peer', 'keepalive.go', 'case late && !c.full.Load():', 'case late || !c.full.Load():', 'TestSlowReaderIsNotCut'),
('messages not yet taken count against the peer', 'keepalive.go', 'case late && !c.full.Load():', 'case late:', 'TestTalkativePeerDuringNewIsNotCut'),
('peer not answered while New runs', 'call.go', '\t\t\tch.begin() // the token', '\t\t\t// the token', 'TestLiveCallsAreNotCut'),
('read goroutine not stopped', 'call.go', '\tdefer ch.stop()\n', '', 'TestPeerGoneDuringASlowNewLeavesNothing'),
('no header limit', 'server.go', '\t\tReadHeaderTimeout: headerTimeout,\n', '', 'TestPlainHTTPLimits'),
('no idle limit', 'server.go', '\t\tIdleTimeout:       idleTimeout,\n', '', 'TestPlainHTTPLimits'),
('no body limit', 'server.go', '		ReadTimeout:       requestTimeout,\n', '', 'TestPlainHTTPLimits'),
('a limit on the response', 'server.go', '		ReadTimeout:       requestTimeout,\n', '		ReadTimeout:       requestTimeout,\n		WriteTimeout: requestTimeout,\n', 'TestPlainHTTPLimits'),
('New takes damaged keys', 'server.go', '\t\tcfg.PublicKeys = keys\n', '', 'TestKeysInOneEntry'),
('New does not check keys', 'server.go', '\t\t\treturn nil, fmt.Errorf("host: Config.PublicKeys: %w", err)', '\t\t\tkeys = cfg.PublicKeys', 'TestNewRefuses'),
('any length of session_id', 'call.go', ' || len(sessionID) > maxCallerValue', '', 'TestSessionIDLimit'),
('whole session_id in the log', 'call.go', 'clip(sessionID), "")', 'sessionID, "")', 'TestSessionIDLimit'),
('a 1009 without its cause', 'call.go', '\tif errors.Is(ch.readErr, websocket.ErrMessageTooBig) {', '\tif false {', 'TestTooBigIsLogged'),
('token logged on rejection', 'call.go', '"err", clip(err.Error()))', '"err", clip(err.Error()), "auth", r.Header.Get("Authorization"))', 'TestNoTokenInTheLog'),
('token logged on a good call', 'call.go', '"host: call started", "brain", b.Name', '"host: call started", "brain", b.Name, "auth", r.Header.Get("Authorization")', 'TestNoTokenInTheLog'),
('decoded secret logged', 'config.go', '"bytes", len(value))', '"bytes", len(value), "value", value)', 'TestDecodedValueIsNotLogged'),
("ALLOW_UNVERIFIED takes ' 1'", 'config.go', 'os.Getenv("VOQALIZE_ALLOW_UNVERIFIED") == "1"', 'strings.TrimSpace(os.Getenv("VOQALIZE_ALLOW_UNVERIFIED")) == "1"', 'TestOnlyOneAllowsUnverified'),
('ALLOW_UNVERIFIED takes any number', 'config.go', 'os.Getenv("VOQALIZE_ALLOW_UNVERIFIED") == "1"', 'strings.ContainsAny(os.Getenv("VOQALIZE_ALLOW_UNVERIFIED"), "123456789")', 'TestOnlyOneAllowsUnverified'),
('ALLOW_UNVERIFIED takes true', 'config.go', 'os.Getenv("VOQALIZE_ALLOW_UNVERIFIED") == "1"', 'os.Getenv("VOQALIZE_ALLOW_UNVERIFIED") == "1" || os.Getenv("VOQALIZE_ALLOW_UNVERIFIED") == "true"', 'TestOnlyOneAllowsUnverified'),
('decode strips all whitespace', 'config.go', 'strings.TrimRight(string(raw), "\\n")', 'strings.TrimSpace(string(raw))', 'TestDecodingMatchesTheEntrypoint'),
('decode takes a carriage return', 'config.go', 'strings.Contains(encoded, "\\r")', 'false', 'TestDecodingMatchesTheEntrypoint'),
('decode refuses joined parts', 'config.go', 'pad >= 0 {', 'false {', 'TestDecodingMatchesTheEntrypoint'),
('SIGINT not handled', 'main.go', 'syscall.SIGTERM, syscall.SIGINT)', 'syscall.SIGTERM)', 'TestMainDrainsOnSIGINT'),
("end of Run's ctx cuts the drain", 'main.go', 'context.WithoutCancel(ctx)', 'ctx', 'TestRunCtxStartsADrain'),
('no unverified warning', 'main.go', '\tif s.cfg.AllowUnverified {', '\tif false {', 'TestMainDrainsOnSIGINT'),
('path / takes everything', 'server.go', 'pattern = "GET /{$}"', 'pattern = "GET /"', 'TestPathSlashIsThatPathAlone'),
('Close leaves slow requests', 'server.go', '\t\terr = s.http.Close()', '\t\terr = nil', 'TestCloseCutsSlowRequests'),
('a stuck request fails the exit', 'server.go', '\t\terr = s.http.Close()', '\t\terr = errors.Join(err, s.http.Close())', 'TestMainExitsCleanlyPastAStuckRequest'),
('healthz stays 200 when draining', 'server.go', '\tif draining {\n\t\tw.WriteHeader(http.StatusServiceUnavailable)\n\t}\n', '', 'TestMainDrainsOnSIGTERM'),
('Origin checked', 'call.go', 'InsecureSkipVerify: true', 'InsecureSkipVerify: false', 'TestCloseCodesMatchTheSDK'),
('text message passed through', 'keepalive.go', '\t\t\tdata = []byte{}\n', '\t\t\t_ = data\n', 'TestCloseCodesMatchTheSDK'),
('no recover in serveCall', 'call.go', '\t\tif p := recover(); p != nil {\n\t\t\tslog.ErrorContext(ctx, "host: call panicked"', '\t\tif p := any(nil); p != nil {\n\t\t\tslog.ErrorContext(ctx, "host: call panicked"', 'TestPanicOutsideTheHooks'),
('a peer that hung up keeps its place while New runs', 'call.go', '\t\ts.settle(b, c) // the same\n', '', 'TestHangUpDuringNew'),
('a peer that hung up keeps its place while a hook runs', 'call.go', '\t\ts.settle(b, c) // the same\n', '', 'TestHangUpDuringAStuckHook'),
("New's ctx goes on after a hang-up", 'call.go', '\t\tc.hangUp()\n', '', 'TestHangUpDuringNew'),
('the place is freed again when the brain ends', 'server.go', '\t\tc.counted = false\n', '', 'TestHangUpDuringAStuckHook'),
('a drain forgets a call whose peer hung up', 'call.go', '\t\ts.settle(b, c) // the same\n', '\t\ts.remove(b, c)\n', 'TestDrainWaitsForAHungUpCall'),
("a hang-up after New ends New's ctx", 'call.go', '\tdefer context.AfterFunc(c.gone, cancel)()\n', '\tcontext.AfterFunc(c.gone, cancel)\n', 'TestHangUpDuringAStuckHook'),
('New giving up on a hang-up is a failed call', 'call.go', '\t\terr = nil // New gave up', '\t\t// New gave up', 'TestHangUpDuringNew'),
('only the last entry of PublicKeys is used', 'config.go', 'keys = append(keys, split...)', 'keys = split', 'TestEveryPublicKeyIsUsed'),
('only the first entry of PublicKeys is used', 'config.go', '\treturn keys, nil\n}\n\n// splitPEMBundle', '\treturn keys[:min(1, len(keys))], nil\n}\n\n// splitPEMBundle', 'TestEveryPublicKeyIsUsed'),
('RSA keys of 512 bits taken', 'config.go', 'rk.N.BitLen() < 1024', 'rk.N.BitLen() < 512', 'TestShortRSAKeysAreRefused'),
('RSA keys of 1024 bits refused', 'config.go', 'rk.N.BitLen() < 1024', 'rk.N.BitLen() <= 1024', 'TestShortRSAKeysAreRefused'),
('write limit of 20 s', 'keepalive.go', 'writeWithin = 10 *', 'writeWithin = 20 *', 'TestStuckPeerIsDropped'),
('write limit of 9 s', 'keepalive.go', 'writeWithin = 10 *', 'writeWithin = 9 *', 'TestStuckPeerIsDropped'),
('body limit of 10 min', 'server.go', 'requestTimeout = 30 * time.Second', 'requestTimeout = 10 * time.Minute', 'TestPlainHTTPLimits'),
('header limit of 20 s', 'server.go', 'headerTimeout  = 10 *', 'headerTimeout  = 20 *', 'TestPlainHTTPLimits'),
('idle limit of 120 s', 'server.go', 'idleTimeout    = 60 *', 'idleTimeout    = 120 *', 'TestPlainHTTPLimits'),
('a second closer does not wait', 'call.go', '\t\t<-c.closed\n', '', 'TestSecondCloserWaitsForTheFirst'),
('route panic value logged whole', 'server.go', 'clip(fmt.Sprint(p))', 'fmt.Sprint(p)', 'TestLoggedValuesAreClipped'),
('rejection reason logged whole', 'call.go', 'clip(err.Error())', 'err.Error()', 'TestLoggedValuesAreClipped'),
('read before the token is checked', 'call.go', '\tstarted := time.Now()\n', '\tstarted := time.Now()\n\tch.begin()\n', 'TestNothingIsReadBeforeTheToken'),
('restarted never logged', 'call.go', 'context.Cause(c.ended) == errRestart}', 'false}', 'TestDrainDeadlineCloses1012'),
('restarted always logged', 'call.go', 'context.Cause(c.ended) == errRestart}', 'true}', 'TestLogLinesCarryTheCall'),
('a dead peer logged as restarted', 'call.go', 'context.Cause(c.ended) == errRestart}', 'c.ended.Err() != nil}', 'TestStuckPeerIsDropped')]

only=[int(x) for x in sys.argv[1:]]
for m in M:
    assert m[2] in open(f"{SRC}/host/{m[1]}").read(), m[0]
def run(i):
    what,f,a,b,test=M[i-1]; d=f"{D}{i}"
    shutil.rmtree(d,ignore_errors=True); shutil.copytree(SRC,d)
    p=f"{d}/host/{f}"; t=open(p).read(); open(p,"w").write(t.replace(a,b,1))
    if "c.answered" in b:
        q=f"{d}/host/call.go"; t=open(q).read().replace("	closing atomic.Bool\n","	closing atomic.Bool\n	answered bool\n",1); open(q,"w").write(t)
    r=subprocess.run(["go","test","-race","-count=1","-timeout=45s","-run",f"^{test}$","./host/"],cwd=d,env=dict(env,GOMAXPROCS="2"),capture_output=True,text=True)
    shutil.rmtree(d,ignore_errors=True); out=r.stdout+r.stderr
    st="BUILD" if "[build failed]" in out or "setup failed" in out else "CAUGHT" if r.returncode else "MISSED"
    if "no tests to run" in out: st="NOTEST"
    why=[l.strip() for l in out.splitlines() if re.search(r"_test\.go:\d+: |^panic: ",l)][:1]
    return f"{i:2} {st} {what} | {test} | {why}"[:230]+("\n"+out[:500] if st=="BUILD" else "")
with cf.ThreadPoolExecutor(3) as ex:
    for l in ex.map(run,only or range(1,len(M)+1)): print(l,flush=True)
