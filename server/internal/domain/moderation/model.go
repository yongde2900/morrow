package moderation

import (
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

// 審核紀錄的對象類型和動作。
const (
	TargetWork   = "work"
	ActionHide   = "hide"
	ActionUnhide = "unhide"
)

// Action 是一筆審核紀錄；只存對象的 ID，不設外鍵。
type Action struct {
	bun.BaseModel `bun:"table:moderation_actions"`

	ID         uuid.UUID `bun:"id,pk,type:uuid"`
	TargetType string    `bun:"target_type,notnull"`
	TargetID   uuid.UUID `bun:"target_id,type:uuid,notnull"`
	Action     string    `bun:"action,notnull"`
	Reason     *string   `bun:"reason"`
	CreatedAt  time.Time `bun:"created_at,notnull"`
}
