package pusher

import "testing"

func TestBuildMobileNotification(t *testing.T) {
	tests := []struct {
		name, eventType, payload, title, body string
		assignedToYou                         bool
	}{
		{"new order uses description", "order_created", `{"order_description":"Wedding cake – John"}`,
			"Order #252 · New order", "Wedding cake – John", false},
		{"status labels", "status_changed", `{"from":"working","to":"waiting_for_client"}`,
			"Order #252 · Status changed", "Working → Waiting for Client", false},
		{"comment cleanup", "comment_added", `{"text":"[reply:42:Asha:Artwork]\n@[Ravi] The artwork is ready"}`,
			"Order #252 · New comment", "Asha: @Ravi The artwork is ready", false},
		{"direct mention", "user_mentioned", `{"text":"@[Ravi] Please review"}`,
			"Order #252 · Asha mentioned you", "@Ravi Please review", false},
		{"new assignee", "assignees_changed", `{}`,
			"Order #252 · Assigned to you", "Asha assigned this order to you.", true},
		{"assignment changes", "assignees_changed", `{"added_assignee_names":["Ravi"],"removed_assignee_names":["Sam"]}`,
			"Order #252 · Assignees changed", "Asha added Ravi and removed Sam.", false},
		{"due date and time", "due_date_changed", `{"to":"2026-12-23","to_time":"16:30"}`,
			"Order #252 · Due date changed", "Due 23 Dec at 4:30 PM.", false},
		{"removed due date", "due_date_changed", `{"to":""}`,
			"Order #252 · Due date changed", "Due date removed.", false},
		{"priority labels", "priority_changed", `{"from":"medium","to":"high"}`,
			"Order #252 · Priority changed", "Medium → High", false},
		{"details fields", "order_updated", `{"changed_fields":["order description"]}`,
			"Order #252 · Details updated", "Asha updated order description.", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			event := bufferedEvent{evType: tc.eventType, actorName: "Asha", payload: []byte(tc.payload), assignedToYou: tc.assignedToYou}
			title, body := buildNotification("Order #252", []bufferedEvent{event})
			if title != tc.title || body != tc.body {
				t.Fatalf("got %q / %q, want %q / %q", title, body, tc.title, tc.body)
			}
		})
	}
}

func TestBuildMobileNotificationForMultipleUpdates(t *testing.T) {
	title, body := buildNotification("Order #252", []bufferedEvent{
		{evType: "comment_added", payload: []byte(`{"text":"Review the design"}`)},
		{evType: "status_changed", payload: []byte(`{"from":"working","to":"making"}`)},
	})
	if title != "Order #252" || body != "2 updates" {
		t.Fatalf("got %q / %q", title, body)
	}
}
