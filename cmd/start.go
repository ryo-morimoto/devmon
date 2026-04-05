package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/spf13/cobra"

	"github.com/ryo-morimoto/devmon/internal/chrome"
	"github.com/ryo-morimoto/devmon/internal/logging"
	"github.com/ryo-morimoto/devmon/internal/monitor"
	"github.com/ryo-morimoto/devmon/internal/portless"
	"github.com/ryo-morimoto/devmon/internal/process"
	"github.com/ryo-morimoto/devmon/internal/project"
)

const (
	sessionStatusStarting = "starting"
	sessionStatusReady    = "ready"
	sessionStatusDegraded = "degraded"
	sessionStatusFailed   = "failed"
	sessionStatusStopped  = "stopped"
)

const (
	targetStatusStarting = "starting"
	targetStatusReady    = "ready"
	targetStatusStopped  = "stopped"
	targetStatusFailed   = "failed"
)

type startConfig struct {
	Command            string
	Targets            []string
	All                bool
	Primary            string
	RoutingMode        portless.RoutingMode
	Headless           bool
	StartupTimeout     time.Duration
	CDPPort            int
	CDPURL             string
	Port               int
	AutoMeasure        bool
	AutoMeasureProfile string
}

type startTargetPlan struct {
	Name        string
	RouteName   string
	Dir         string
	Command     string
	ExecCommand string
}

type startPlan struct {
	Targets     []startTargetPlan
	Primary     string
	RoutingMode portless.RoutingMode
	Warnings    []string
}

type startTargetResult struct {
	Name      string `json:"name"`
	RouteName string `json:"routeName,omitempty"`
	Command   string `json:"command"`
	Status    string `json:"status"`
	PID       int    `json:"pid,omitempty"`
	AppURL    string `json:"appURL,omitempty"`
}

type startResult struct {
	SessionID     string              `json:"sessionId"`
	Status        string              `json:"status"`
	RoutingMode   string              `json:"routingMode"`
	PrimaryTarget string              `json:"primaryTarget"`
	AppURL        string              `json:"appURL,omitempty"`
	Targets       []startTargetResult `json:"targets"`
	LogDir        string              `json:"logDir"`
	Warnings      []string            `json:"warnings,omitempty"`
	Errors        []string            `json:"errors,omitempty"`
}

type targetExit struct {
	Name string
	Err  error
}

type monitorRuntime struct {
	done <-chan error
	stop func()
}

func (r startResult) String() string {
	return fmt.Sprintf("session=%s status=%s routing=%s primary=%s app_url=%s", r.SessionID, r.Status, r.RoutingMode, r.PrimaryTarget, r.AppURL)
}

func newStartCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start dev server targets and begin monitoring",
		RunE: func(cmd *cobra.Command, args []string) error {
			options, err := resolveRootOptions(cmd)
			if err != nil {
				return err
			}

			config, err := resolveStartConfig(cmd)
			if err != nil {
				return err
			}

			plan, err := resolveStartPlan(config)
			if err != nil {
				return err
			}

			logDir, err := logging.DefaultDir(options.logDir)
			if err != nil {
				return err
			}

			store, err := logging.OpenStore(logDir)
			if err != nil {
				return err
			}
			defer func() { _ = store.Close() }()

			ctx, stop := signal.NotifyContext(cmd.Context(), shutdownSignals()...)
			defer stop()

			stderrf(cmd, "logging to %s", store.Path())

			result := newStartResult(logDir, plan)
			if err := persistSessionState(logDir, result); err != nil {
				return err
			}
			runner := process.Runner{Store: store}

			managed, exits, indexByName, err := startTargets(ctx, runner, plan, result)
			if err != nil {
				result.Status = sessionStatusFailed
				result.Errors = append(result.Errors, err.Error())
				return errors.Join(err, persistSessionState(logDir, result))
			}

			if err := enforceStartupWindow(ctx, managed, exits, indexByName, config.StartupTimeout, result); err != nil {
				stopManagedTargets(managed)
				result.Status = sessionStatusFailed
				result.Errors = append(result.Errors, err.Error())
				return errors.Join(err, persistSessionState(logDir, result))
			}

			populateTargetURLs(ctx, config, plan, result)

			monitor, warning := startCDPAutoMonitor(ctx, store, config)
			if warning != "" {
				result.Warnings = append(result.Warnings, warning)
				if result.Status == sessionStatusReady {
					result.Status = sessionStatusDegraded
				}
				stderrf(cmd, "%s", warning)
			}

			if err := persistSessionState(logDir, result); err != nil {
				stopManagedTargets(managed)
				return err
			}

			if err := writeOutput(cmd, options.format, result); err != nil {
				stopManagedTargets(managed)
				return err
			}

			autoMeasureConfig, autoMeasureConfigErr := buildAutoMeasureConfig(config)
			if autoMeasureConfigErr != nil {
				stopManagedTargets(managed)
				return autoMeasureConfigErr
			}

			autoMeasureRuntime, autoMeasureWarning := startAutoMeasureRuntime(ctx, store, result, autoMeasureConfig, config.AutoMeasure)
			if autoMeasureWarning != "" {
				result.Warnings = append(result.Warnings, autoMeasureWarning)
				stderrf(cmd, "%s", autoMeasureWarning)
			}

			runtimeErr := awaitRuntime(ctx, cmd, store, managed, exits, indexByName, monitor, autoMeasureRuntime, result)
			return errors.Join(runtimeErr, persistSessionState(logDir, result))
		},
	}

	cmd.Flags().String("command", "", "Command used to start a single dev server target.")
	cmd.Flags().StringSlice("target", nil, "Target name(s) to start from detected scripts.dev entries.")
	cmd.Flags().Bool("all", false, "Start all detected scripts.dev targets.")
	cmd.Flags().String("primary", "", "Primary target name used as the browser-facing app URL in multi-target sessions.")
	cmd.Flags().String("routing", string(portless.RoutingModeAuto), "Routing mode: auto, portless, direct.")
	cmd.Flags().Int("port", 0, "Expected app port in direct mode when app URL cannot be inferred automatically.")
	cmd.Flags().Bool("headless", true, "Launch Chrome in headless mode when devmon owns the browser process.")
	cmd.Flags().String("cdp", "", "Existing browser WebSocket URL for CDP monitoring.")
	cmd.Flags().Int("cdp-port", 9222, "Existing CDP HTTP port to auto-discover browser WebSocket URL.")
	cmd.Flags().Duration("startup-timeout", 30*time.Second, "Startup observation window before targets are considered ready.")
	cmd.Flags().Bool("auto-measure", true, "Enable low-frequency automatic score measurements during runtime.")
	cmd.Flags().String("auto-measure-profile", autoMeasureProfileBalanced, "Automatic measurement profile: conservative, balanced, responsive.")

	return cmd
}

func resolveStartConfig(cmd *cobra.Command) (*startConfig, error) {
	command, err := cmd.Flags().GetString("command")
	if err != nil {
		return nil, err
	}
	targets, err := cmd.Flags().GetStringSlice("target")
	if err != nil {
		return nil, err
	}
	all, err := cmd.Flags().GetBool("all")
	if err != nil {
		return nil, err
	}
	primary, err := cmd.Flags().GetString("primary")
	if err != nil {
		return nil, err
	}
	routingRaw, err := cmd.Flags().GetString("routing")
	if err != nil {
		return nil, err
	}
	routingMode, err := portless.ParseRoutingMode(routingRaw)
	if err != nil {
		return nil, err
	}
	headless, err := cmd.Flags().GetBool("headless")
	if err != nil {
		return nil, err
	}
	startupTimeout, err := cmd.Flags().GetDuration("startup-timeout")
	if err != nil {
		return nil, err
	}
	cdpPort, err := cmd.Flags().GetInt("cdp-port")
	if err != nil {
		return nil, err
	}
	cdpURL, err := cmd.Flags().GetString("cdp")
	if err != nil {
		return nil, err
	}
	port, err := cmd.Flags().GetInt("port")
	if err != nil {
		return nil, err
	}
	autoMeasure, err := cmd.Flags().GetBool("auto-measure")
	if err != nil {
		return nil, err
	}
	autoMeasureProfile, err := cmd.Flags().GetString("auto-measure-profile")
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(command) != "" && (len(targets) > 0 || all) {
		return nil, fmt.Errorf("--command cannot be combined with --target or --all")
	}

	return &startConfig{
		Command:            strings.TrimSpace(command),
		Targets:            targets,
		All:                all,
		Primary:            strings.TrimSpace(primary),
		RoutingMode:        routingMode,
		Headless:           headless,
		StartupTimeout:     startupTimeout,
		CDPPort:            cdpPort,
		CDPURL:             strings.TrimSpace(cdpURL),
		Port:               port,
		AutoMeasure:        autoMeasure,
		AutoMeasureProfile: strings.TrimSpace(strings.ToLower(autoMeasureProfile)),
	}, nil
}

func buildAutoMeasureConfig(config *startConfig) (autoMeasureConfig, error) {
	profile := strings.TrimSpace(strings.ToLower(config.AutoMeasureProfile))
	if profile == "" {
		profile = autoMeasureProfileBalanced
	}

	var cfg autoMeasureConfig
	switch profile {
	case autoMeasureProfileConservative:
		cfg = conservativeAutoMeasureConfig()
	case autoMeasureProfileBalanced:
		cfg = defaultAutoMeasureConfig()
	case autoMeasureProfileResponsive:
		cfg = responsiveAutoMeasureConfig()
	default:
		return autoMeasureConfig{}, fmt.Errorf("unsupported --auto-measure-profile %q (allowed: %s, %s, %s)", profile, autoMeasureProfileConservative, autoMeasureProfileBalanced, autoMeasureProfileResponsive)
	}

	if err := validateAutoMeasureConfig(cfg); err != nil {
		return autoMeasureConfig{}, err
	}

	return cfg, nil
}

func resolveStartPlan(config *startConfig) (*startPlan, error) {
	selectedTargets := make([]startTargetPlan, 0)

	if config.Command != "" {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("resolve working directory: %w", err)
		}
		name := "app"
		if config.Primary != "" {
			name = config.Primary
		}
		selectedTargets = append(selectedTargets, startTargetPlan{
			Name:      name,
			RouteName: sanitizeRouteName(name),
			Dir:       cwd,
			Command:   config.Command,
		})
		if config.Primary == "" {
			config.Primary = name
		}
	} else {
		detection, err := project.Detect(".")
		if err != nil {
			return nil, err
		}

		selected, err := selectDetectedTargets(detection.Targets, config.Targets, config.All)
		if err != nil {
			return nil, err
		}

		for _, target := range selected {
			selectedTargets = append(selectedTargets, startTargetPlan{
				Name:      target.Name,
				RouteName: target.RouteName,
				Dir:       target.Dir,
				Command:   target.Command,
			})
		}
	}

	if len(selectedTargets) == 0 {
		return nil, fmt.Errorf("no targets selected")
	}

	if len(selectedTargets) == 1 {
		if config.Primary == "" {
			config.Primary = selectedTargets[0].Name
		}
		if config.Primary != selectedTargets[0].Name {
			return nil, fmt.Errorf("--primary %q does not match selected target %q", config.Primary, selectedTargets[0].Name)
		}
	} else {
		if config.Primary == "" {
			return nil, fmt.Errorf("--primary is required when starting multiple targets")
		}
		if !containsTarget(selectedTargets, config.Primary) {
			return nil, fmt.Errorf("--primary %q is not part of selected targets", config.Primary)
		}
	}

	routingMode, warnings, err := resolveRoutingMode(config.RoutingMode)
	if err != nil {
		return nil, err
	}

	for idx := range selectedTargets {
		execCommand := selectedTargets[idx].Command
		if routingMode == portless.RoutingModePortless {
			execCommand = portless.WrapRunCommand(selectedTargets[idx].RouteName, execCommand)
		}
		selectedTargets[idx].ExecCommand = execCommand
	}

	return &startPlan{
		Targets:     selectedTargets,
		Primary:     config.Primary,
		RoutingMode: routingMode,
		Warnings:    warnings,
	}, nil
}

func selectDetectedTargets(detected []project.Target, targetFilters []string, all bool) ([]project.Target, error) {
	if len(detected) == 0 {
		return nil, fmt.Errorf("no scripts.dev targets detected")
	}

	if all {
		return detected, nil
	}

	if len(targetFilters) == 0 {
		if len(detected) == 1 {
			return detected, nil
		}
		return nil, fmt.Errorf("multiple targets detected; use --target or --all")
	}

	selected := make([]project.Target, 0, len(targetFilters))
	for _, filter := range targetFilters {
		filter = strings.TrimSpace(filter)
		if filter == "" {
			continue
		}

		idx := slices.IndexFunc(detected, func(target project.Target) bool {
			return target.Name == filter || target.RouteName == filter
		})
		if idx < 0 {
			return nil, fmt.Errorf("target %q not found in detected scripts.dev targets", filter)
		}
		selected = append(selected, detected[idx])
	}

	if len(selected) == 0 {
		return nil, fmt.Errorf("no valid targets selected")
	}

	return selected, nil
}

func resolveRoutingMode(requested portless.RoutingMode) (portless.RoutingMode, []string, error) {
	available := portless.IsAvailable()

	switch requested {
	case portless.RoutingModeAuto:
		if available {
			return portless.RoutingModePortless, nil, nil
		}
		return portless.RoutingModeDirect, []string{"portless not found; falling back to direct routing"}, nil
	case portless.RoutingModePortless:
		if !available {
			return "", nil, fmt.Errorf("routing mode portless requested but portless binary is not available")
		}
		return portless.RoutingModePortless, nil, nil
	case portless.RoutingModeDirect:
		return portless.RoutingModeDirect, nil, nil
	default:
		return "", nil, fmt.Errorf("unsupported routing mode %q", requested)
	}
}

func startTargets(ctx context.Context, runner process.Runner, plan *startPlan, result *startResult) (map[string]*process.ManagedProcess, chan targetExit, map[string]int, error) {
	managed := make(map[string]*process.ManagedProcess, len(plan.Targets))
	indexByName := map[string]int{}

	for idx, target := range plan.Targets {
		managedProcess, err := runner.Start(ctx, process.CommandSpec{
			Name:    target.Name,
			Command: target.ExecCommand,
			Dir:     target.Dir,
		})
		if err != nil {
			stopManagedTargets(managed)
			return nil, nil, nil, fmt.Errorf("start target %s: %w", target.Name, err)
		}

		managed[target.Name] = managedProcess
		indexByName[target.Name] = idx
		result.Targets[idx].PID = managedProcess.PID()
	}

	exits := make(chan targetExit, len(managed))
	for name, managedProcess := range managed {
		go func(targetName string, targetProcess *process.ManagedProcess) {
			exits <- targetExit{Name: targetName, Err: targetProcess.Wait()}
		}(name, managedProcess)
	}

	return managed, exits, indexByName, nil
}

func enforceStartupWindow(ctx context.Context, managed map[string]*process.ManagedProcess, exits chan targetExit, indexByName map[string]int, startupTimeout time.Duration, result *startResult) error {
	if startupTimeout <= 0 {
		for idx := range result.Targets {
			result.Targets[idx].Status = targetStatusReady
		}
		if result.Status == sessionStatusStarting {
			result.Status = sessionStatusReady
		}
		return nil
	}

	timer := time.NewTimer(startupTimeout)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return fmt.Errorf("startup interrupted: %w", ctx.Err())
	case earlyExit := <-exits:
		idx := indexByName[earlyExit.Name]
		result.Targets[idx].Status = targetStatusFailed
		message := fmt.Sprintf("startup failed: target %s exited before ready", earlyExit.Name)
		if earlyExit.Err != nil {
			message = fmt.Sprintf("%s: %v", message, earlyExit.Err)
		}
		return fmt.Errorf("%s", message)
	case <-timer.C:
		for idx := range result.Targets {
			if result.Targets[idx].Status == targetStatusStarting {
				result.Targets[idx].Status = targetStatusReady
			}
		}
		if result.Status == sessionStatusStarting {
			result.Status = sessionStatusReady
		}
		return nil
	}
}

func populateTargetURLs(ctx context.Context, config *startConfig, plan *startPlan, result *startResult) {
	switch plan.RoutingMode {
	case portless.RoutingModePortless:
		for idx, target := range plan.Targets {
			targetCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			url, err := portless.GetURL(targetCtx, target.RouteName)
			cancel()
			if err != nil {
				result.Warnings = append(result.Warnings, fmt.Sprintf("failed to resolve portless url for target %s: %v", target.Name, err))
				if result.Status == sessionStatusReady {
					result.Status = sessionStatusDegraded
				}
				continue
			}
			result.Targets[idx].AppURL = url
			if target.Name == result.PrimaryTarget {
				result.AppURL = url
			}
		}
	case portless.RoutingModeDirect:
		if config.Port > 0 {
			url := fmt.Sprintf("http://127.0.0.1:%d", config.Port)
			for idx := range result.Targets {
				if result.Targets[idx].Name == result.PrimaryTarget {
					result.Targets[idx].AppURL = url
					result.AppURL = url
					break
				}
			}
		} else {
			result.Warnings = append(result.Warnings, "direct routing active and no --port specified; app_url is unavailable")
		}
	}
}

func startCDPAutoMonitor(ctx context.Context, store *logging.Store, config *startConfig) (*monitorRuntime, string) {
	if strings.TrimSpace(config.CDPURL) != "" {
		runtime, err := startRemoteMonitor(ctx, store, config.CDPURL)
		if err != nil {
			return nil, fmt.Sprintf("cdp attach via --cdp failed: %v", err)
		}
		return runtime, ""
	}

	if config.CDPPort > 0 {
		wsURL, err := chrome.DiscoverWebSocketURL(ctx, config.CDPPort)
		if err == nil {
			runtime, attachErr := startRemoteMonitor(ctx, store, wsURL)
			if attachErr == nil {
				return runtime, ""
			}
			return nil, fmt.Sprintf("cdp auto-discovery found endpoint but attach failed: %v", attachErr)
		}
	}

	runtime, err := startOwnedMonitor(ctx, store, config.Headless)
	if err != nil {
		return nil, fmt.Sprintf("cdp auto-detection could not attach to an existing browser and owned browser launch failed: %v", err)
	}

	return runtime, ""
}

func startRemoteMonitor(ctx context.Context, store *logging.Store, wsURL string) (*monitorRuntime, error) {
	targetCtx, cancel, err := chrome.Dial(ctx, wsURL)
	if err != nil {
		return nil, err
	}

	session := monitor.Session{Store: store}
	done := make(chan error, 1)
	go func() {
		done <- session.Run(targetCtx)
	}()

	return &monitorRuntime{done: done, stop: cancel}, nil
}

func startOwnedMonitor(ctx context.Context, store *logging.Store, headless bool) (*monitorRuntime, error) {
	browserOutput := &logging.LineWriter{Store: store, Source: "chrome", Level: "info"}
	cdpOutput := &logging.LineWriter{Store: store, Source: "cdp", Level: "debug"}
	cdpBrowserOutput := &logging.LineWriter{Store: store, Source: "cdp-browser", Level: "debug"}

	chromeCtx, cancel, err := chrome.Launch(
		ctx,
		headless,
		browserOutput,
		[]chromedp.ContextOption{
			chromedp.WithDebugf(func(format string, args ...any) {
				_, _ = fmt.Fprintf(cdpOutput, format+"\n", args...)
			}),
		},
		[]chromedp.BrowserOption{
			chromedp.WithBrowserDebugf(func(format string, args ...any) {
				_, _ = fmt.Fprintf(cdpBrowserOutput, format+"\n", args...)
			}),
		},
	)
	if err != nil {
		_ = browserOutput.Flush()
		_ = cdpOutput.Flush()
		_ = cdpBrowserOutput.Flush()
		return nil, err
	}

	session := monitor.Session{Store: store}
	done := make(chan error, 1)
	go func() {
		done <- session.Run(chromeCtx)
	}()

	stop := func() {
		cancel()
		_ = browserOutput.Flush()
		_ = cdpOutput.Flush()
		_ = cdpBrowserOutput.Flush()
	}

	return &monitorRuntime{done: done, stop: stop}, nil
}

func awaitRuntime(ctx context.Context, cmd *cobra.Command, store *logging.Store, managed map[string]*process.ManagedProcess, exits chan targetExit, indexByName map[string]int, monitorRuntime *monitorRuntime, autoMeasureRuntime *autoMeasureRuntime, result *startResult) error {
	alive := make(map[string]bool, len(managed))
	for name := range managed {
		alive[name] = true
	}
	aliveCount := len(alive)

	hadProcessFailure := false
	monitorDone := (<-chan error)(nil)
	if monitorRuntime != nil {
		monitorDone = monitorRuntime.done
	}
	autoMeasureDone := (<-chan error)(nil)
	if autoMeasureRuntime != nil {
		autoMeasureDone = autoMeasureRuntime.done
	}

	stopOnce := sync.Once{}
	stopManaged := func() {
		stopOnce.Do(func() {
			stopManagedTargets(managed)
		})
	}

	for aliveCount > 0 {
		select {
		case <-ctx.Done():
			stopManaged()
			if autoMeasureRuntime != nil {
				autoMeasureRuntime.stop()
				autoMeasureRuntime = nil
				autoMeasureDone = nil
			}
		case exit := <-exits:
			if !alive[exit.Name] {
				continue
			}

			alive[exit.Name] = false
			aliveCount--
			idx := indexByName[exit.Name]

			if exit.Err != nil {
				hadProcessFailure = true
				result.Targets[idx].Status = targetStatusFailed
				result.Status = sessionStatusDegraded
				message := fmt.Sprintf("target %s exited with error: %v", exit.Name, exit.Err)
				result.Warnings = append(result.Warnings, message)
				stderrf(cmd, "%s", message)
			} else {
				result.Targets[idx].Status = targetStatusStopped
			}

			if autoMeasureRuntime != nil && exit.Name == result.PrimaryTarget {
				autoMeasureRuntime.stop()
				autoMeasureRuntime = nil
				autoMeasureDone = nil
			}
		case monitorErr := <-monitorDone:
			monitorDone = nil
			if monitorErr != nil {
				result.Status = sessionStatusDegraded
				message := fmt.Sprintf("cdp monitoring failed: %v", monitorErr)
				result.Warnings = append(result.Warnings, message)
				stderrf(cmd, "%s", message)
				_ = store.Append(logging.Entry{
					Timestamp: time.Now().UTC(),
					Source:    "devmon",
					Level:     "error",
					Message:   message,
				})
			}
		case autoMeasureErr := <-autoMeasureDone:
			autoMeasureDone = nil
			if autoMeasureErr != nil {
				message := fmt.Sprintf("auto-measure orchestration failed: %v", autoMeasureErr)
				result.Warnings = append(result.Warnings, message)
				stderrf(cmd, "%s", message)
				_ = store.Append(logging.Entry{
					Timestamp: time.Now().UTC(),
					Source:    "devmon",
					Level:     "error",
					Message:   message,
				})
			}
		}
	}

	if monitorRuntime != nil && monitorRuntime.stop != nil {
		monitorRuntime.stop()
	}
	if autoMeasureRuntime != nil && autoMeasureRuntime.stop != nil {
		autoMeasureRuntime.stop()
	}

	if hadProcessFailure {
		result.Status = sessionStatusFailed
		return fmt.Errorf("one or more targets exited with error")
	}

	if result.Status == sessionStatusReady {
		result.Status = sessionStatusStopped
	}

	return nil
}

func newStartResult(logDir string, plan *startPlan) *startResult {
	targets := make([]startTargetResult, 0, len(plan.Targets))
	for _, target := range plan.Targets {
		targets = append(targets, startTargetResult{
			Name:      target.Name,
			RouteName: target.RouteName,
			Command:   target.ExecCommand,
			Status:    targetStatusStarting,
		})
	}

	warnings := make([]string, 0, len(plan.Warnings))
	warnings = append(warnings, plan.Warnings...)

	status := sessionStatusStarting
	if len(warnings) > 0 {
		status = sessionStatusDegraded
	}

	return &startResult{
		SessionID:     fmt.Sprintf("sess_%d", time.Now().UnixNano()),
		Status:        status,
		RoutingMode:   string(plan.RoutingMode),
		PrimaryTarget: plan.Primary,
		Targets:       targets,
		Warnings:      warnings,
		LogDir:        logDir,
	}
}

func persistSessionState(logDir string, result *startResult) error {
	if result == nil {
		return fmt.Errorf("start result is required")
	}

	targets := make([]logging.SessionTargetState, 0, len(result.Targets))
	for _, target := range result.Targets {
		targets = append(targets, logging.SessionTargetState{
			Name:      target.Name,
			RouteName: target.RouteName,
			Status:    target.Status,
			AppURL:    target.AppURL,
		})
	}

	return logging.WriteSessionState(logDir, logging.SessionState{
		SessionID:     result.SessionID,
		Status:        result.Status,
		RoutingMode:   result.RoutingMode,
		PrimaryTarget: result.PrimaryTarget,
		AppURL:        result.AppURL,
		Targets:       targets,
		UpdatedAt:     time.Now().UTC(),
	})
}

func stopManagedTargets(managed map[string]*process.ManagedProcess) {
	for _, targetProcess := range managed {
		_ = targetProcess.Stop()
	}
}

func containsTarget(targets []startTargetPlan, name string) bool {
	for _, target := range targets {
		if target.Name == name {
			return true
		}
	}
	return false
}

func sanitizeRouteName(name string) string {
	name = strings.TrimSpace(strings.ToLower(name))
	if name == "" {
		return "app"
	}

	replacer := strings.NewReplacer("@", "", "/", "-", "_", "-", " ", "-")
	name = replacer.Replace(name)
	name = strings.Trim(name, "-.")
	if name == "" {
		return "app"
	}

	return name
}
