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
const version = "0.15.1"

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
		case "reset-password":
			if len(args) != 2 {
				return errors.New("use: reset-password USERNAME")
			}
			return resetPassword(args[1])
		default:
			return fmt.Errorf("unknown command %q (use version, healthcheck or reset-password)", args[0])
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

	setupCode := "DEVE-LOPM-ENT2" // DEV only listens on this machine
	if !cfg.Dev {
		setupCode = server.NewSetupCode()
	}
	stopping := make(chan struct{})
	events := live.NewManager(st)
	handler, err := server.New(cfg, st, events, setupCode, web.Dist(), stopping)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	// No WriteTimeout: live updates keep a response open for the whole event.
	// ReadTimeout cuts off a request sent very slowly; live channels lift it.
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 20 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 32 << 10}
	srv.RegisterOnShutdown(func() { close(stopping) })
	go events.Tidy(ctx)
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	slog.Info("Thunderpoll is running", "version", version, "address", cfg.URL(), "listening", ln.Addr().String())
	if done, err := st.HasUsers(ctx); err != nil {
		return err
	} else if !done {
		// The part after # stays in the browser, so it never reaches a proxy's log.
		slog.Info("Open this link to create your account", "link", cfg.URL()+"/host#"+setupCode)
	}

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

func resetPassword(username string) error {
	dir := os.Getenv("DATA_DIR")
	if dir == "" {
		dir = "data"
	}
	if os.Getenv("THUNDERPOLL_CONTAINER") == "1" {
		if err := dropPrivileges(dir); err != nil {
			return err
		}
	}
	ctx := context.Background()
	st, err := store.Open(ctx, dir)
	if err != nil {
		return err
	}
	defer st.Close()
	password, err := server.ResetPassword(ctx, st, username)
	if err != nil {
		return err
	}
	fmt.Printf("New password: %s\nSign in with it, then change it under Account.\n", password)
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
