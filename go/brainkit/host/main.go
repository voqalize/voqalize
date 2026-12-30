package host

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/voqalize/voqalize-go"
)

// Main is a brain binary's whole main function: it logs JSON to stderr, serves
// brains as the environment configures them (see [ConfigFromEnv]) and drains on
// SIGTERM or SIGINT. It returns after a drain that cut no call, and exits with
// status 1 if the server could not run or a drain cut calls.
func Main(brains ...Brain) { MainWith(nil, brains...) }

// MainWith is Main with a last word on the configuration, for what the
// environment does not carry, such as Config.RequireAgents.
func MainWith(edit func(*Config), brains ...Brain) {
	slog.SetDefault(slog.New(voqalize.NewLogHandler(os.Stderr, voqalize.LogOptions{JSON: true})))
	cfg, err := ConfigFromEnv()
	if err == nil {
		if edit != nil {
			edit(&cfg)
		}
		err = Run(context.Background(), cfg, brains...)
	}
	if err != nil {
		slog.Error("host: stopped", "err", err)
		os.Exit(1)
	}
}

// Run serves brains until SIGTERM, SIGINT or the end of ctx, then drains for up
// to Config.DrainTimeout, still answering /_healthz, and stops. A second signal
// ends the drain at once. It returns nil after a clean drain.
func Run(ctx context.Context, cfg Config, brains ...Brain) error {
	// Before the server starts, so no signal finds the default handler.
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(signals)
	s, err := New(cfg, brains...)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return err
	}
	return s.run(ctx, ln, signals)
}

func (s *Server) run(ctx context.Context, ln net.Listener, signals <-chan os.Signal) error {
	names := make([]string, len(s.brains))
	for i, b := range s.brains {
		names[i] = b.Name
	}
	slog.InfoContext(ctx, "host: serving", "addr", ln.Addr().String(), "git_sha", s.cfg.GitSHA, "brains", names)
	if s.cfg.AllowUnverified {
		slog.WarnContext(ctx, "host: tokens are NOT checked (AllowUnverified); for local development only")
	}
	served := make(chan error, 1)
	go func() { served <- s.Serve(ln) }()
	select {
	case err := <-served:
		return err
	case <-signals:
	case <-ctx.Done():
	}

	dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.cfg.DrainTimeout)
	defer cancel()
	go func() {
		select {
		case <-signals:
			cancel()
		case <-dctx.Done():
		}
	}()
	err := s.Drain(dctx)
	return errors.Join(err, s.Close(), <-served)
}
