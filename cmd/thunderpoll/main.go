// Command thunderpoll runs the whole app: server, screens and database in one file.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"thunderpoll/internal/config"
	"thunderpoll/internal/live"
	"thunderpoll/internal/server"
	"thunderpoll/internal/store"
	"thunderpoll/web"
)

// version matches the newest release in CHANGELOG.md and its Git tag.
const version = "0.1.0"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Thunderpoll could not start:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "version":
			fmt.Println(version)
			return nil
		case "healthcheck":
			return healthcheck()
		default:
			return fmt.Errorf("unknown command %q (use version or healthcheck)", args[0])
		}
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	if os.Getenv("THUNDERPOLL_CONTAINER") == "1" {
		if err := dropPrivileges(cfg.DataDir); err != nil {
			return err
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.DataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	hostCode := "DEVE-LOPM-ENT2" // DEV only listens on this machine
	if !cfg.Dev {
		hostCode = server.NewHostCode()
	}
	stopping := make(chan struct{})
	handler, err := server.New(cfg, st, live.NewManager(st), hostCode, web.Dist(), stopping)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	// No WriteTimeout: live updates keep a response open for the whole event.
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	srv.RegisterOnShutdown(func() { close(stopping) })
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	slog.Info("Thunderpoll is running", "version", version, "address", cfg.URL(), "listening", ln.Addr().String())
	slog.Info("To run the event, open the host page and enter this code", "page", cfg.URL()+"/host", "code", hostCode)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	slog.Info("Stopping")
	closing, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := srv.Shutdown(closing); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}

func healthcheck() error {
	client := http.Client{Timeout: 4 * time.Second}
	res, err := client.Get("http://127.0.0.1:" + config.Port + "/healthz")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("unhealthy: %s", res.Status)
	}
	return nil
}
