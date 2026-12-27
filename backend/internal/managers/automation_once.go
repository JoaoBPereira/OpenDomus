package managers

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"od/internal/models"
)

const (
	oneTimeRetry  = time.Minute    // between the tries of a step that failed
	oneTimeExpiry = 24 * time.Hour // a step this late is given up
)

// isOneTime is true for the automations that delete themselves: their timers have a date (At)
// instead of a cron. Each timer is a step, and the automation is deleted after the last one.
func isOneTime(graph models.AutomationGraph) bool {
	for _, node := range graph.Nodes {
		if node.At != nil {
			return true
		}
	}
	return false
}

// validateOneTime accepts only timers with a date connected to actions: the steps run without
// evaluating the graph
func validateOneTime(graph models.AutomationGraph) error {
	for _, node := range graph.Nodes {
		if node.At == nil && !isAction(node.Type) {
			return fmt.Errorf("node %q: a one-time automation has only timers with a date and actions", node.ID)
		}
	}
	return nil
}

// oneTimeSteps returns the last timer that is due and the first one that is not (nil when there is
// none). Only the last due one matters: after a restart it says what the earlier ones led to.
func oneTimeSteps(graph models.AutomationGraph, now time.Time) (due *models.AutomationNode, next *models.AutomationNode) {
	for i := range graph.Nodes {
		node := &graph.Nodes[i]
		switch {
		case node.At == nil:
		case node.At.After(now):
			if next == nil || node.At.Before(*next.At) {
				next = node
			}
		case due == nil || node.At.After(*due.At):
			due = node
		}
	}
	return due, next
}

// runOneTime runs the step that is due, then waits for the next one, or deletes the automation
// when it was the last. A step that fails is tried again until the next one is due. done is the
// step that already ran.
func (manager *AutomationsManager) runOneTime(running *runningAutomation, done *models.AutomationNode) {
	if manager.isStopped(running) {
		return
	}
	now := time.Now()
	due, next := oneTimeSteps(running.Graph, now)

	wait := oneTimeRetry
	if due != nil && due != done {
		if manager.runStep(running, due) || now.Sub(*due.At) > oneTimeExpiry {
			done = due
		}
	}
	if due == nil || due == done {
		if next == nil {
			if manager.deleteOneTime(running) {
				return
			}
		} else {
			wait = time.Until(*next.At)
		}
	} else if next != nil {
		wait = min(wait, time.Until(*next.At))
	}

	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	if !running.stopped {
		running.waits["step"] = time.AfterFunc(wait, func() { manager.runOneTime(running, done) })
	}
}

// runStep runs the actions connected to the timer, except those that worked on an earlier try; false
// when one failed
func (manager *AutomationsManager) runStep(running *runningAutomation, timer *models.AutomationNode) bool {
	log := slog.With("run", newRunID())
	succeeded := true
	for _, edge := range running.Graph.Edges {
		if edge.From != timer.ID {
			continue
		}
		for _, node := range running.Graph.Nodes {
			key := timer.ID + "/" + node.ID
			if node.ID != edge.To || running.ran[key] {
				continue
			}
			var err error
			manager.mutex.Lock()
			run := manager.turnFor(node)
			manager.mutex.Unlock()
			run(func() {
				err = manager.runAction(log.With("node", node.ID), node, running.Name+": "+manager.nodeName(node))
			})
			if err != nil {
				succeeded = false
				continue
			}
			running.ran[key] = true
		}
	}
	return succeeded
}

// deleteOneTime deletes the finished automation, unless it was changed in the meantime
func (manager *AutomationsManager) deleteOneTime(running *runningAutomation) bool {
	if manager.isStopped(running) {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), jobTimeout)
	defer cancel()
	if _, err := manager.db.Exec(ctx, "DELETE FROM public.automation WHERE id = $1", running.ID); err != nil {
		slog.Error(running.Name+": deleting the finished automation failed", "err", err)
		return false
	}
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	if !running.stopped {
		manager.stopOne(running.ID)
	}
	slog.Info(running.Name + ": finished and deleted")
	return true
}

func (manager *AutomationsManager) isStopped(running *runningAutomation) bool {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	return running.stopped
}
