//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const serviceName = "Demiurge"

type demiService struct {
	runFn func(ctx context.Context) error
}

func (m *demiService) Execute(_ []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	const cmdsAccepted = svc.AcceptStop | svc.AcceptShutdown
	changes <- svc.Status{State: svc.StartPending}

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- m.runFn(ctx)
	}()

	changes <- svc.Status{State: svc.Running, Accepts: cmdsAccepted}

	for {
		select {
		case err := <-errCh:
			cancel()
			changes <- svc.Status{State: svc.StopPending}
			if err != nil {
				return false, 1
			}
			return false, 0
		case c := <-r:
			switch c.Cmd {
			case svc.Interrogate:
				changes <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				changes <- svc.Status{State: svc.StopPending}
				cancel()
				if stopErr := <-errCh; stopErr != nil && !errors.Is(stopErr, context.Canceled) {
					return false, 1
				}
				return false, 0
			}
		}
	}
}

func isRunningAsService() bool {
	ok, err := svc.IsWindowsService()
	return err == nil && ok
}

func runAsWindowsService(runFn func(ctx context.Context) error) error {
	return svc.Run(serviceName, &demiService{runFn: runFn})
}

func handleServiceControl(action, configPath string) error {
	switch action {
	case "install":
		exePath, err := os.Executable()
		if err != nil {
			return err
		}
		exePath, _ = filepath.Abs(exePath)
		m, err := mgr.Connect()
		if err != nil {
			return fmt.Errorf("connect SCM (run as Administrator): %w", err)
		}
		defer func() { _ = m.Disconnect() }()

		if existing, openErr := m.OpenService(serviceName); openErr == nil {
			_ = existing.Close()
			return fmt.Errorf("service %s already exists", serviceName)
		}
		var args []string
		if configPath != "" {
			absCfg, _ := filepath.Abs(configPath)
			args = append(args, "-config", absCfg)
		}
		s, err := m.CreateService(serviceName, exePath, mgr.Config{
			DisplayName: "Demiurge Lightweight AI ALM",
			Description: "Requirements, EARS Specifications, GitHub Polling & 3-Stage Consistency Verification Server",
			StartType:   mgr.StartAutomatic,
		}, args...)
		if err != nil {
			return err
		}
		defer func() { _ = s.Close() }()
		fmt.Printf("Windows service %q installed successfully (%s)\n", serviceName, exePath)
		return nil

	case "uninstall":
		m, err := mgr.Connect()
		if err != nil {
			return err
		}
		defer func() { _ = m.Disconnect() }()
		s, err := m.OpenService(serviceName)
		if err != nil {
			return err
		}
		defer func() { _ = s.Close() }()
		if delErr := s.Delete(); delErr != nil {
			return delErr
		}
		fmt.Printf("Windows service %q uninstalled.\n", serviceName)
		return nil

	case "start":
		m, err := mgr.Connect()
		if err != nil {
			return err
		}
		defer func() { _ = m.Disconnect() }()
		s, err := m.OpenService(serviceName)
		if err != nil {
			return err
		}
		defer func() { _ = s.Close() }()
		return s.Start()

	case "stop":
		m, err := mgr.Connect()
		if err != nil {
			return err
		}
		defer func() { _ = m.Disconnect() }()
		s, err := m.OpenService(serviceName)
		if err != nil {
			return err
		}
		defer func() { _ = s.Close() }()
		_, err = s.Control(svc.Stop)
		if err != nil {
			return err
		}
		time.Sleep(500 * time.Millisecond)
		fmt.Printf("Windows service %q stop requested.\n", serviceName)
		return nil

	default:
		return fmt.Errorf("unknown -svc action %q (use: install, uninstall, start, stop)", action)
	}
}
