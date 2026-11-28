package agent

import (
	"context"
	"errors"
	"fmt"
)

// AbortCause names why an agent run's context was cancelled. Every cancellation
// site should attach one so the activity trace can report the real initiator.
type AbortCause struct {
	Code  string
	Short string
	Text  string
}

func (c *AbortCause) Error() string { return c.Text }

func cause(code, short, text string) *AbortCause {
	return &AbortCause{Code: code, Short: short, Text: text}
}

// Causef builds a cause that includes runtime-specific detail.
func Causef(code, short, format string, args ...any) *AbortCause {
	return &AbortCause{Code: code, Short: short, Text: fmt.Sprintf(format, args...)}
}

var (
	// Task-level execution context.
	AbortPausedByUser = cause("paused_by_user", "User paused the task",
		"The user paused the task via the task control API (POST /api/tasks/{id}/control, action=pause). This Planner/Worker run was cancelled; running intents are returned to the frontier (open) and will be claimed and run from the start after resume")
	AbortPausedByOrchestrator = cause("paused_by_orchestrator", "Orchestrator agent paused the task",
		"The orchestrator agent called pause_task on this task. This Planner/Worker run was cancelled; running intents are returned to the frontier (open) and will re-run after resume")
	AbortTaskDeleted = cause("task_deleted", "Task was deleted",
		"The task is being deleted (DELETE /api/tasks/{id}); the delete barrier cancelled this task's running Planner, Worker, and main agent; results from this run will not be used")
	AbortPausedOnReload = cause("paused_on_reload", "Backend restored the task's paused state",
		"On startup the backend restored the paused state from the database. This run was cancelled; normally no agent is running during recovery")
	AbortGoalMet = cause("goal_met", "Planner judged the task goal met",
		"The planner judged the task goal met and set the task to done, then cancelled still-running workers; those intents are marked stopped, not failed")
	AbortSettleDrainTimeout = cause("settle_drain_timeout", "Task timeout settle wait exhausted",
		"After the task hit timeout, the engine waited for running workers to finish gracefully, but the 90s drain grace was not enough so a hard cancel ran; intents are marked exhausted; facts and assets written during settle are kept")

	// Per-work context.
	AbortKilledByPlanner = cause("killed_by_planner", "Planner terminated this intent",
		"The planner called kill_work on this intent, usually because the direction was wrong or no longer valuable; the intent is marked stopped and will not be reclaimed automatically")
	AbortWorkPausedByUser = cause("work_paused_by_user", "User paused this worker intent",
		"The user paused a running worker. This call was cancelled and the intent became paused; registered intents, facts, findings, and activity are kept; after resume it runs again from the start")
	AbortWorkCancelledByUser = cause("work_cancelled_by_user", "User deleted this worker intent",
		"The user deleted a running worker. This call was cancelled; after the worker leaves the write section the server applies the chosen delete mode — soft delete only marks deleted and keeps outputs, hard delete cascades the intent and downstream nodes only it supports")
	AbortWorkFinished = cause("work_finished", "Worker finished normally and released context",
		"The worker finished normally; the engine released its context in detachWork. This is not an interruption; if it appears in an abort message, cancel and completion raced")
	AbortPausedRaceGuard = cause("paused_race_guard", "Refused new run while task is paused",
		"While the task is paused the engine refuses to issue a new execution context, to stop a claim/pause race from starting a worker; claimed intents are returned to the frontier")

	// Main Agent and standalone conversation contexts.
	AbortChatStoppedByUser = cause("chat_stopped_by_user", "User stopped this chat turn",
		"The user clicked stop and aborted this main-agent or conversation-agent turn. Activity already produced is kept; the next message can still be sent")
	AbortChatPausedWithTask = cause("chat_paused_with_task", "Task pause also stopped main-agent chat",
		"When the user paused the task, the running main-agent chat was cancelled too. Activity already produced is kept; resume does not automatically replay this turn")
	AbortChatTurnFinished = cause("chat_turn_finished", "Chat turn finished normally and released context",
		"This chat turn finished normally; the server is releasing this turn's context. This is not an interruption; if it appears in an abort message, cancel and completion raced")

	// Process-level and per-run hard backstop.
	AbortShutdown = cause("shutdown", "Backend process is shutting down",
		"The backend received SIGINT or SIGTERM and is restarting, updating, or shutting down. All running agents are cancelled; after restart leftover running intents reset to open and re-run")
	AbortRunHardTimeout = cause("run_hard_timeout", "Per-run hard timeout backstop fired",
		"A single run exceeded the soft wall-clock budget plus grace, meaning a model request or tool never returned so normal turn-boundary settle could not run. Check the last tool call that had not returned before the abort")
)

// AbortReason resolves the named cause attached to a cancelled run context.
func AbortReason(ctx context.Context) (code, short, text string, ok bool) {
	c := context.Cause(ctx)
	if c == nil {
		return "", "", "", false
	}
	var ac *AbortCause
	if errors.As(c, &ac) {
		return ac.Code, ac.Short, ac.Text, true
	}
	switch {
	case errors.Is(c, context.DeadlineExceeded):
		return "deadline_exceeded", "Upstream context hit deadline",
			"Upstream context hit deadline, but the setter did not attach a named cause via WithTimeoutCause: " + c.Error(), true
	case errors.Is(c, context.Canceled):
		return "canceled_no_cause", "Canceller attached no named cause",
			"Upstream context was cancelled without context.WithCancelCause; register a cause in agent/cancelcause.go and wire that cancel site", true
	default:
		return "other", firstLine(c.Error(), 80), c.Error(), true
	}
}
