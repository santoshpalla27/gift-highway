package pusher

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var (
	replyMarker   = regexp.MustCompile(`^\[reply:[^\]]+\]\s*`)
	mentionMarker = regexp.MustCompile(`@\[([^\]]+)\]`)
)

var statusLabels = map[string]string{
	"yet_to_start": "Yet to Start", "working": "Working",
	"waiting_for_client": "Waiting for Client", "making": "Making",
	"done": "Done", "delivered": "Delivered", "cancelled": "Cancelled",
}

var priorityLabels = map[string]string{
	"low": "Low", "medium": "Medium", "high": "High", "urgent": "Urgent",
}

func buildNotification(orderTitle string, events []bufferedEvent) (string, string) {
	if len(events) > 1 {
		return orderTitle, fmt.Sprintf("%d updates", len(events))
	}
	action, body := eventCopy(events[0])
	return orderTitle + " · " + action, body
}

func eventCopy(event bufferedEvent) (action, body string) {
	var payload struct {
		OrderDescription string   `json:"order_description"`
		From             string   `json:"from"`
		To               string   `json:"to"`
		ToTime           string   `json:"to_time"`
		Text             string   `json:"text"`
		FileName         string   `json:"file_name"`
		CustomerName     string   `json:"customer_name"`
		Added            []string `json:"added_assignee_names"`
		Removed          []string `json:"removed_assignee_names"`
		ChangedFields    []string `json:"changed_fields"`
	}
	_ = json.Unmarshal(event.payload, &payload)
	actor := strings.TrimSpace(event.actorName)
	if actor == "" {
		actor = "A team member"
	}
	switch event.evType {
	case "order_created":
		if strings.TrimSpace(payload.OrderDescription) != "" {
			return "New order", payload.OrderDescription
		}
		return "New order", actor + " created this order."
	case "status_changed":
		return "Status changed", labelChange(statusLabels, payload.From, payload.To)
	case "priority_changed":
		return "Priority changed", labelChange(priorityLabels, payload.From, payload.To)
	case "due_date_changed":
		if payload.To == "" {
			return "Due date changed", "Due date removed."
		}
		date, err := time.Parse(time.DateOnly, payload.To)
		if err != nil {
			return "Due date changed", "The due date was updated."
		}
		body := "Due " + date.Format("2 Jan")
		if dueTime, err := time.Parse("15:04", payload.ToTime); err == nil {
			body += " at " + dueTime.Format("3:04 PM")
		}
		return "Due date changed", body + "."
	case "comment_added":
		if text := previewText(payload.Text); text != "" {
			return "New comment", actor + ": " + text
		}
		return "New comment", actor + " left a comment."
	case "user_mentioned":
		if text := previewText(payload.Text); text != "" {
			return actor + " mentioned you", text
		}
		return actor + " mentioned you", "Open the order to read the comment."
	case "attachment_added":
		filename := strings.TrimSpace(payload.FileName)
		if filename == "" {
			filename = "a file"
		}
		return "Attachment added", actor + " added " + filename + "."
	case "assignees_changed":
		if event.assignedToYou {
			return "Assigned to you", actor + " assigned this order to you."
		}
		var changes []string
		if len(payload.Added) > 0 {
			changes = append(changes, "added "+strings.Join(payload.Added, ", "))
		}
		if len(payload.Removed) > 0 {
			changes = append(changes, "removed "+strings.Join(payload.Removed, ", "))
		}
		if len(changes) > 0 {
			return "Assignees changed", actor + " " + strings.Join(changes, " and ") + "."
		}
		return "Assignees changed", actor + " updated the assignees."
	case "order_updated":
		if len(payload.ChangedFields) > 0 {
			return "Details updated", actor + " updated " + strings.Join(payload.ChangedFields, ", ") + "."
		}
		return "Details updated", actor + " updated the order details."
	case "customer_message":
		sender := strings.TrimSpace(payload.CustomerName)
		if sender == "" {
			sender = "Customer"
		}
		if text := previewText(payload.Text); text != "" {
			return "Customer message", sender + ": " + text
		}
		return "Customer message", sender + " sent a message."
	case "customer_attachment":
		return "Customer file", "Customer uploaded a file."
	case "staff_portal_reply":
		if text := previewText(payload.Text); text != "" {
			return "Portal reply", actor + ": " + text
		}
		return "Portal reply", actor + " replied on this order."
	default:
		return "Order updated", "Open the order for details."
	}
}

func labelChange(labels map[string]string, from, to string) string {
	if labels[to] == "" {
		return "Open the order for details."
	}
	if labels[from] == "" {
		return labels[to]
	}
	return labels[from] + " → " + labels[to]
}

func previewText(text string) string {
	text = replyMarker.ReplaceAllString(strings.TrimSpace(text), "")
	text = mentionMarker.ReplaceAllString(text, "@${1}")
	text = strings.Join(strings.Fields(text), " ")
	if runes := []rune(text); len(runes) > 100 {
		return string(runes[:99]) + "…"
	}
	return text
}
