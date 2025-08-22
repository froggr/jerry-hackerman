package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// TodoItem represents a task in the plan
type PlanTask struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	Status      string    `json:"status"` // pending, in_progress, completed, blocked
	Priority    int       `json:"priority,omitempty"` // 1-5, 1 being highest
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	Subtasks    []string   `json:"subtasks,omitempty"`
}

// PlanProgress tracks overall plan progress
type PlanProgress struct {
	Tasks        map[string]*PlanTask `json:"tasks"`
	TotalTasks   int                  `json:"total_tasks"`
	Completed    int                  `json:"completed"`
	InProgress   int                  `json:"in_progress"`
	LastUpdated  time.Time            `json:"last_updated"`
}

// Global plan storage (in memory for now)
var currentPlan = &PlanProgress{
	Tasks: make(map[string]*PlanTask),
}

// managePlan handles various plan/todo operations
func (te *ToolExecutor) managePlan(argsJSON string) string {
	var args struct {
		Action      string   `json:"action"` // add, update, list, complete, remove, clear, summary
		ID          string   `json:"id,omitempty"`
		Title       string   `json:"title,omitempty"`
		Description string   `json:"description,omitempty"`
		Status      string   `json:"status,omitempty"`
		Priority    int      `json:"priority,omitempty"`
		Subtasks    []string `json:"subtasks,omitempty"`
	}
	
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return fmt.Sprintf("Error parsing arguments: %v", err)
	}
	
	switch args.Action {
	case "add":
		return te.addPlanTask(args.Title, args.Description, args.Priority, args.Subtasks)
	case "update":
		return te.updatePlanTask(args.ID, args.Status, args.Description)
	case "complete":
		return te.completePlanTask(args.ID)
	case "list":
		return te.listPlanTasks()
	case "summary":
		return te.getPlanSummary()
	case "remove":
		return te.removePlanTask(args.ID)
	case "clear":
		return te.clearPlan()
	default:
		return "Unknown action. Use: add, update, list, complete, remove, clear, summary"
	}
}

// addPlanTask adds a new task to the plan
func (te *ToolExecutor) addPlanTask(title, description string, priority int, subtasks []string) string {
	if title == "" {
		return "Error: Task title is required"
	}
	
	// Generate simple ID
	id := fmt.Sprintf("task_%d", len(currentPlan.Tasks)+1)
	
	if priority == 0 {
		priority = 3 // Default medium priority
	}
	
	task := &PlanTask{
		ID:          id,
		Title:       title,
		Description: description,
		Status:      "pending",
		Priority:    priority,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
		Subtasks:    subtasks,
	}
	
	currentPlan.Tasks[id] = task
	currentPlan.TotalTasks++
	currentPlan.LastUpdated = time.Now()
	
	return fmt.Sprintf("✅ Added task: %s (ID: %s)\nPriority: %s\nStatus: pending", 
		title, id, getPriorityEmoji(priority))
}

// updatePlanTask updates an existing task
func (te *ToolExecutor) updatePlanTask(id, status, description string) string {
	task, exists := currentPlan.Tasks[id]
	if !exists {
		return fmt.Sprintf("Error: Task %s not found", id)
	}
	
	// Update status tracking
	if task.Status == "in_progress" {
		currentPlan.InProgress--
	} else if task.Status == "completed" {
		currentPlan.Completed--
	}
	
	if status != "" {
		task.Status = status
		if status == "in_progress" {
			currentPlan.InProgress++
		} else if status == "completed" {
			now := time.Now()
			task.CompletedAt = &now
			currentPlan.Completed++
		}
	}
	
	if description != "" {
		task.Description = description
	}
	
	task.UpdatedAt = time.Now()
	currentPlan.LastUpdated = time.Now()
	
	return fmt.Sprintf("✅ Updated task: %s\nStatus: %s", task.Title, task.Status)
}

// completePlanTask marks a task as completed
func (te *ToolExecutor) completePlanTask(id string) string {
	return te.updatePlanTask(id, "completed", "")
}

// listPlanTasks lists all tasks in the plan
func (te *ToolExecutor) listPlanTasks() string {
	if len(currentPlan.Tasks) == 0 {
		return "📋 No tasks in current plan. Use manage_plan with action:'add' to create tasks."
	}
	
	var result strings.Builder
	result.WriteString("📋 CURRENT PLAN TASKS\n")
	result.WriteString("====================\n\n")
	
	// Group by status
	var pending, inProgress, completed, blocked []*PlanTask
	
	for _, task := range currentPlan.Tasks {
		switch task.Status {
		case "pending":
			pending = append(pending, task)
		case "in_progress":
			inProgress = append(inProgress, task)
		case "completed":
			completed = append(completed, task)
		case "blocked":
			blocked = append(blocked, task)
		}
	}
	
	// Show in progress first
	if len(inProgress) > 0 {
		result.WriteString("🚀 IN PROGRESS:\n")
		for _, task := range inProgress {
			result.WriteString(formatTask(task))
		}
		result.WriteString("\n")
	}
	
	// Then pending
	if len(pending) > 0 {
		result.WriteString("📝 PENDING:\n")
		for _, task := range pending {
			result.WriteString(formatTask(task))
		}
		result.WriteString("\n")
	}
	
	// Then blocked
	if len(blocked) > 0 {
		result.WriteString("🚫 BLOCKED:\n")
		for _, task := range blocked {
			result.WriteString(formatTask(task))
		}
		result.WriteString("\n")
	}
	
	// Finally completed
	if len(completed) > 0 {
		result.WriteString("✅ COMPLETED:\n")
		for _, task := range completed {
			result.WriteString(formatTask(task))
		}
	}
	
	return result.String()
}

// formatTask formats a single task for display
func formatTask(task *PlanTask) string {
	var result strings.Builder
	
	result.WriteString(fmt.Sprintf("  %s [%s] %s\n", 
		getPriorityEmoji(task.Priority), task.ID, task.Title))
	
	if task.Description != "" {
		result.WriteString(fmt.Sprintf("     %s\n", task.Description))
	}
	
	if len(task.Subtasks) > 0 {
		result.WriteString("     Subtasks:\n")
		for _, subtask := range task.Subtasks {
			result.WriteString(fmt.Sprintf("       • %s\n", subtask))
		}
	}
	
	return result.String()
}

// getPlanSummary returns a summary of the current plan
func (te *ToolExecutor) getPlanSummary() string {
	totalTasks := len(currentPlan.Tasks)
	if totalTasks == 0 {
		return "📊 No active plan. Start by adding tasks!"
	}
	
	// Calculate stats
	completed := 0
	inProgress := 0
	pending := 0
	blocked := 0
	
	for _, task := range currentPlan.Tasks {
		switch task.Status {
		case "completed":
			completed++
		case "in_progress":
			inProgress++
		case "pending":
			pending++
		case "blocked":
			blocked++
		}
	}
	
	completionPercent := 0
	if totalTasks > 0 {
		completionPercent = (completed * 100) / totalTasks
	}
	
	// Create progress bar
	progressBar := createProgressBar(completionPercent)
	
	return fmt.Sprintf(`📊 PLAN PROGRESS SUMMARY
========================
%s %d%%

📈 Status Breakdown:
  ✅ Completed:   %d
  🚀 In Progress: %d
  📝 Pending:     %d
  🚫 Blocked:     %d
  ─────────────────
  📋 Total:       %d

Last Updated: %s`,
		progressBar, completionPercent,
		completed, inProgress, pending, blocked, totalTasks,
		currentPlan.LastUpdated.Format("15:04:05"))
}

// removePlanTask removes a task from the plan
func (te *ToolExecutor) removePlanTask(id string) string {
	task, exists := currentPlan.Tasks[id]
	if !exists {
		return fmt.Sprintf("Error: Task %s not found", id)
	}
	
	// Update counters
	if task.Status == "completed" {
		currentPlan.Completed--
	} else if task.Status == "in_progress" {
		currentPlan.InProgress--
	}
	currentPlan.TotalTasks--
	
	delete(currentPlan.Tasks, id)
	currentPlan.LastUpdated = time.Now()
	
	return fmt.Sprintf("🗑️ Removed task: %s", task.Title)
}

// clearPlan clears all tasks
func (te *ToolExecutor) clearPlan() string {
	taskCount := len(currentPlan.Tasks)
	currentPlan = &PlanProgress{
		Tasks:       make(map[string]*PlanTask),
		LastUpdated: time.Now(),
	}
	return fmt.Sprintf("🗑️ Cleared %d tasks from plan", taskCount)
}

// Helper functions

func getPriorityEmoji(priority int) string {
	switch priority {
	case 1:
		return "🔴" // Highest
	case 2:
		return "🟠" // High
	case 3:
		return "🟡" // Medium
	case 4:
		return "🟢" // Low
	case 5:
		return "🔵" // Lowest
	default:
		return "⚪" // Unknown
	}
}

func createProgressBar(percent int) string {
	filled := percent / 5  // Each block represents 5%
	empty := 20 - filled
	
	bar := "["
	for i := 0; i < filled; i++ {
		bar += "█"
	}
	for i := 0; i < empty; i++ {
		bar += "░"
	}
	bar += "]"
	
	return bar
}