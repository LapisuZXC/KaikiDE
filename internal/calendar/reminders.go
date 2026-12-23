package calendar

import (
	"context"
	"fmt"
)

// CheckReminders inspects today's unfinished events and dispatches deduplicated
// alerts: one the reminder lead ahead (see classifyReminderWindow) and one at
// the start.
func (s *Service) CheckReminders(ctx context.Context) ([]ReminderEvent, error) {
	now := s.deps.Now()
	today := now.Format("2006-01-02")
	curMin := now.Hour()*60 + now.Minute()

	items, err := s.LoadDayItems(today)
	if err != nil {
		return nil, err
	}
	lead, _, err := s.reminderLead()
	if err != nil {
		return nil, err
	}

	s.remMu.Lock()
	if s.remDay != today {
		clear(s.remSent)
		s.remDay = today
	}
	pending := s.collectDueRemindersLocked(today, curMin, lead, items)
	s.remMu.Unlock()

	fired := make([]ReminderEvent, 0, len(pending))
	for _, p := range pending {
		if err := ctx.Err(); err != nil {
			s.unmarkReminder(p.key)
			continue
		}
		if s.deps.Notifier != nil {
			if err := s.deps.Notifier.Notify(ctx, p.summary, p.ev.Title, p.ev.Urgency); err != nil {
				// Clear sent flag on delivery failure so the next tick retries.
				s.unmarkReminder(p.key)
				continue
			}
		}
		fired = append(fired, p.ev)
	}
	if ctx.Err() != nil {
		return fired, ctx.Err()
	}
	return fired, nil
}

type dueReminder struct {
	key     string
	summary string
	ev      ReminderEvent
}

func (s *Service) collectDueRemindersLocked(today string, curMin, lead int, items []DayItem) []dueReminder {
	var due []dueReminder
	for _, it := range items {
		if it.Kind != "event" || it.Done || it.StartMin == nil {
			continue
		}
		diff := *it.StartMin - curMin
		stage, urgency, summary, ok := classifyReminderWindow(diff, lead, it.TimeStr)
		if !ok {
			continue
		}
		key := fmt.Sprintf("%s|%d|%s|%s", today, *it.StartMin, it.Title, stage)
		if s.remSent[key] {
			continue
		}
		s.remSent[key] = true
		due = append(due, dueReminder{
			key:     key,
			summary: summary,
			ev: ReminderEvent{
				Day:     today,
				Stage:   stage,
				TimeStr: it.TimeStr,
				Title:   it.Title,
				Urgency: urgency,
			},
		})
	}
	return due
}

func (s *Service) unmarkReminder(key string) {
	s.remMu.Lock()
	delete(s.remSent, key)
	s.remMu.Unlock()
}

// reminderWindowMin is how long the early reminder stays due: the check runs
// on a ticker, and a tick that comes late or fails to deliver must not lose
// the reminder.
const reminderWindowMin = 3

// classifyReminderWindow sorts an event that starts in diff minutes. The early
// reminder is due from lead minutes ahead; a lead of 0 switches it off. Its
// window never reaches the start, which has a reminder of its own.
func classifyReminderWindow(diff, lead int, timeStr string) (stage, urgency, summary string, ok bool) {
	switch {
	case lead > 0 && diff <= lead && diff > lead-reminderWindowMin && diff >= 1:
		return "pre", "normal", fmt.Sprintf("Upcoming in %d min · %s", diff, timeStr), true
	case diff >= -1 && diff <= 0:
		return "now", "critical", fmt.Sprintf("Starting now · %s", timeStr), true
	default:
		return "", "", "", false
	}
}
