package db

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/legacymarketing"
	"gorm.io/gorm"
)

// RunCustomerStatusRefresh updates the cloud follow-up statuses used by Java.
func RunCustomerStatusRefresh(ctx context.Context, database *gorm.DB, mailchimp *legacymarketing.Client) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if err := refreshCustomerStatuses(ctx, database, time.Now(), mailchimp); err != nil {
			log.Printf("[customer-status] update failed: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

type customerActivity struct {
	ID               int
	Email, Language  string
	Status           string `gorm:"column:customerstatus"`
	RegistrationTime *int64 `gorm:"column:registrationtime"`
	LastLoginTime    *int64 `gorm:"column:lastlogintime"`
	InactiveState    int    `gorm:"column:inactivestate"`
	PauseState       int    `gorm:"column:pausestate"`
	AbandonState     int    `gorm:"column:abandonstate"`
}

func refreshCustomerStatuses(ctx context.Context, database *gorm.DB, now time.Time, mailchimp *legacymarketing.Client) error {
	var changed []customerActivity
	err := database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var customers []customerActivity
		if err := tx.Raw(`SELECT id, email, language, customerstatus, registrationtime, lastlogintime, inactivestate, pausestate, abandonstate
			FROM customers WHERE customerstatus IN
				('customer.new', 'customer.active', 'customer.inactive', 'customer.pause', 'customer.abandon')
			ORDER BY id FOR UPDATE SKIP LOCKED`).Scan(&customers).Error; err != nil {
			return err
		}
		for _, current := range customers {
			next := current.afterActivityCheck(now.UnixMilli())
			if next == current {
				continue
			}
			if err := tx.Exec(`UPDATE customers SET customerstatus = ?, inactivestate = ?,
				pausestate = ?, abandonstate = ? WHERE id = ?`, next.Status, next.InactiveState,
				next.PauseState, next.AbandonState, next.ID).Error; err != nil {
				return err
			}
			if mailchimp != nil {
				changed = append(changed, next)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, customer := range changed {
		if ctx.Err() != nil {
			break
		}
		mailchimp.Tag(ctx, customer.Email, customer.mailchimpTag())
	}
	return nil
}

func (customer customerActivity) mailchimpTag() string {
	var tag string
	var stage int
	switch customer.Status {
	case "customer.inactive":
		tag, stage = "inactive", customer.InactiveState
	case "customer.pause":
		tag, stage = "pause", customer.PauseState
	case "customer.abandon":
		tag, stage = "abandon", customer.AbandonState
	default:
		return ""
	}
	if stage == 2 {
		tag += "_2"
	}
	if language := strings.TrimSpace(customer.Language); language != "" {
		tag += "_" + language
	}
	return tag
}

func (customer customerActivity) afterActivityCheck(now int64) customerActivity {
	since := customer.RegistrationTime
	if customer.LastLoginTime != nil {
		since = customer.LastLoginTime
		if customer.Status == "customer.new" || customer.Status == "customer.inactive" {
			customer.Status = "customer.active"
		}
	}
	if since == nil {
		return customer
	}

	days := (now - *since) / (24 * time.Hour).Milliseconds()
	switch {
	case days > 43:
		customer.Status = "customer.denial"
	case days > 29:
		customer.advanceStatus("customer.abandon", &customer.AbandonState, 2)
	case days > 15:
		customer.advanceStatus("customer.abandon", &customer.AbandonState, 1)
	case days > 8:
		customer.pauseOrMarkInactive(2)
	case days > 3:
		customer.pauseOrMarkInactive(1)
	}
	return customer
}

func (customer *customerActivity) pauseOrMarkInactive(stage int) {
	if customer.LastLoginTime == nil {
		customer.advanceStatus("customer.inactive", &customer.InactiveState, stage)
	} else {
		customer.advanceStatus("customer.pause", &customer.PauseState, stage)
	}
}

func (customer *customerActivity) advanceStatus(status string, recorded *int, stage int) {
	if *recorded < stage {
		*recorded = stage
		customer.Status = status
	}
}
