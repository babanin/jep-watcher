package detector

import (
	"time"

	"github.com/ivanfetch/jep-watcher/internal/storage"
)

type ChangeType string

const (
	ChangeTypeNew       ChangeType = "new"
	ChangeTypeStatus    ChangeType = "status"
	ChangeTypeContent   ChangeType = "content"
	ChangeTypeWithdrawn ChangeType = "withdrawn"
)

type ChangeEvent struct {
	Type       ChangeType
	JEPNumber  int
	JEPTitle   string
	JEPStatus  string
	OldValue   string
	NewValue   string
	DetectedAt time.Time
}

type Detector struct{}

func New() *Detector {
	return &Detector{}
}

func (d *Detector) DetectIndexChanges(stored *storage.JEPIndex, current []*storage.JEPEntry) []ChangeEvent {
	var events []ChangeEvent
	now := time.Now()

	currentMap := make(map[int]*storage.JEPEntry)
	for _, entry := range current {
		currentMap[entry.Number] = entry
	}

	for num, oldEntry := range stored.JEPs {
		newEntry, exists := currentMap[num]
		if !exists {
			events = append(events, ChangeEvent{
				Type:       ChangeTypeWithdrawn,
				JEPNumber:  num,
				JEPTitle:   oldEntry.Title,
				JEPStatus:  oldEntry.Status,
				OldValue:   oldEntry.Status,
				DetectedAt: now,
			})
		} else if oldEntry.Status != newEntry.Status {
			events = append(events, ChangeEvent{
				Type:       ChangeTypeStatus,
				JEPNumber:  num,
				JEPTitle:   newEntry.Title,
				JEPStatus:  newEntry.Status,
				OldValue:   oldEntry.Status,
				NewValue:   newEntry.Status,
				DetectedAt: now,
			})
		}
	}

	for num, entry := range currentMap {
		if _, exists := stored.JEPs[num]; !exists {
			events = append(events, ChangeEvent{
				Type:       ChangeTypeNew,
				JEPNumber:  num,
				JEPTitle:   entry.Title,
				JEPStatus:  entry.Status,
				DetectedAt: now,
			})
		}
	}

	return events
}

func (d *Detector) DetectContentChange(stored *storage.JEPContent, current *storage.JEPContent) *ChangeEvent {
	if stored == nil || current == nil {
		return nil
	}

	if stored.Updated != current.Updated || stored.ContentHash != current.ContentHash {
		return &ChangeEvent{
			Type:       ChangeTypeContent,
			JEPNumber:  current.Number,
			JEPTitle:   current.Title,
			OldValue:   stored.Content,
			NewValue:   current.Content,
			DetectedAt: time.Now(),
		}
	}

	return nil
}

func (d *Detector) NeedsContentCheck(stored *storage.JEPContent, currentEntry *storage.JEPEntry, currentUpdated time.Time) bool {
	if stored == nil {
		return true
	}

	if !stored.Updated.IsZero() && !currentUpdated.IsZero() {
		return stored.Updated.Before(currentUpdated)
	}

	return true
}
