package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type legacyMessageFilter struct {
	legacyTimeFilter
	PageNum       int
	PageSize      int
	DeviceFilter  string
	MessageFilter string
	SortValue     string
	Status        *int
	Export        bool
}

type LegacyMessageRow struct {
	ID           int     `json:"id"`
	CustomerID   int     `json:"customerId" gorm:"column:customerid"`
	DeviceID     int     `json:"deviceId" gorm:"column:deviceid"`
	DeviceNumber *string `json:"deviceNumber" gorm:"column:devicenumber"`
	TS           int64   `json:"ts" gorm:"column:ts"`
}

type legacyPushMessage struct {
	LegacyMessageRow
	MessageType *string `json:"messageType" gorm:"column:messagetype"`
	Payload     *string `json:"payload"`
}

type legacyTextMessage struct {
	LegacyMessageRow
	Message *string `json:"message"`
	Status  int     `json:"status"`
}

func LegacySearchMessages(push bool) func(*gin.Context, *gorm.DB, int) {
	return func(c *gin.Context, database *gorm.DB, customerID int) {
		filter := legacyMessageFilter{PageNum: 1, PageSize: 50}
		if !decodeLegacyJSON(c, &filter) {
			return
		}
		table := "plugin_messaging_messages"
		if push {
			table = "plugin_push_messages"
		}
		query := database.Table(table+" m").Select("m.*, d.number AS devicenumber").
			Joins("LEFT JOIN devices d ON d.id = m.deviceid AND d.customerid = m.customerid").
			Where("m.customerid = ?", customerID)
		if value := strings.TrimSpace(filter.DeviceFilter); value != "" {
			query = query.Where("d.number ILIKE ?", "%"+value+"%")
		}
		if value := strings.TrimSpace(filter.MessageFilter); value != "" {
			pattern := "%" + value + "%"
			if push {
				query = query.Where("(m.messagetype ILIKE ? OR m.payload ILIKE ?)", pattern, pattern)
			} else {
				query = query.Where("m.message ILIKE ?", pattern)
			}
		}
		if !push && filter.Status != nil && *filter.Status != -1 {
			query = query.Where("m.status = ?", *filter.Status)
		}
		query = filter.apply(query, "m.ts")
		order := "m.ts DESC, m.id DESC"
		if filter.Export {
			order = "m.ts ASC, m.id ASC"
		}
		if filter.SortValue == "deviceNumber" {
			order = "d.number ASC, " + order
		}
		if push {
			writeLegacyPage[legacyPushMessage](c, query, order, filter.PageNum, filter.PageSize, "legacy-push-search")
		} else {
			writeLegacyPage[legacyTextMessage](c, query, order, filter.PageNum, filter.PageSize, "legacy-messaging-search")
		}
	}
}

// LegacyDeletePluginHistory constructs deletes for a fixed plugin table supplied at registration.
func LegacyDeletePluginHistory(table string, purge bool) func(*gin.Context, *gorm.DB, int) {
	return func(c *gin.Context, database *gorm.DB, customerID int) {
		query := "DELETE FROM " + table + " WHERE customerid = ?"
		args := []any{customerID}
		if purge {
			days, err := strconv.ParseInt(c.Param("days"), 10, 32)
			if err != nil {
				c.Status(http.StatusBadRequest)
				return
			}
			if days > 0 {
				query += " AND ts <= ?"
				args = append(args, time.Now().UnixMilli()-days*86400000)
			}
		} else {
			id, ok := parseLegacyRouteID(c, "id")
			if !ok {
				return
			}
			query += " AND id = ?"
			args = append(args, id)
		}
		legacyPublicResult(c, database.Exec(query, args...).Error, "legacy-delete-plugin-history")
	}
}

type legacyPushSchedule struct {
	ID                int     `json:"id" gorm:"column:id"`
	CustomerID        int     `json:"customerId" gorm:"column:customerid"`
	DeviceID          int     `json:"deviceId" gorm:"column:deviceid"`
	GroupID           int     `json:"groupId" gorm:"column:groupid"`
	ConfigurationID   int     `json:"configurationId" gorm:"column:configurationid"`
	DeviceNumber      *string `json:"deviceNumber" gorm:"column:devicenumber"`
	GroupName         *string `json:"groupName" gorm:"column:groupname"`
	ConfigurationName *string `json:"configurationName" gorm:"column:configurationname"`
	Target            *string `json:"target" gorm:"column:target"`
	Scope             string  `json:"scope" gorm:"column:scope"`
	MessageType       *string `json:"messageType" gorm:"column:messagetype"`
	Payload           *string `json:"payload" gorm:"column:payload"`
	Comment           *string `json:"comment" gorm:"column:comment"`
	Min               *string `json:"min" gorm:"column:min"`
	MinBit            *string `json:"minBit" gorm:"column:minbit"`
	Hour              *string `json:"hour" gorm:"column:hour"`
	HourBit           *string `json:"hourBit" gorm:"column:hourbit"`
	Day               *string `json:"day" gorm:"column:day"`
	DayBit            *string `json:"dayBit" gorm:"column:daybit"`
	Weekday           *string `json:"weekday" gorm:"column:weekday"`
	WeekdayBit        *string `json:"weekdayBit" gorm:"column:weekdaybit"`
	Month             *string `json:"month" gorm:"column:month"`
	MonthBit          *string `json:"monthBit" gorm:"column:monthbit"`
}

func LegacySearchPushTasks(c *gin.Context, database *gorm.DB, customerID int) {
	filter := legacyMessageFilter{PageNum: 1, PageSize: 50}
	if !decodeLegacyJSON(c, &filter) {
		return
	}
	query := database.Table("plugin_push_schedule t").
		Select(`t.*, t.minbit::text AS minbit, t.hourbit::text AS hourbit, t.daybit::text AS daybit,
			t.weekdaybit::text AS weekdaybit, t.monthbit::text AS monthbit,
			d.number AS devicenumber, g.name AS groupname, cfg.name AS configurationname,
			CASE t.scope WHEN 'device' THEN d.number WHEN 'group' THEN g.name
			WHEN 'configuration' THEN cfg.name ELSE 'all' END AS target`).
		Joins("LEFT JOIN devices d ON d.id = t.deviceid AND d.customerid = t.customerid").
		Joins("LEFT JOIN groups g ON g.id = t.groupid AND g.customerid = t.customerid").
		Joins("LEFT JOIN configurations cfg ON cfg.id = t.configurationid AND cfg.customerid = t.customerid").
		Where("t.customerid = ?", customerID)
	if value := strings.TrimSpace(filter.MessageFilter); value != "" {
		pattern := "%" + value + "%"
		query = query.Where(`(t.messagetype ILIKE ? OR t.payload ILIKE ? OR t.comment ILIKE ?
			OR d.number ILIKE ? OR g.name ILIKE ? OR cfg.name ILIKE ?)`, pattern, pattern, pattern, pattern, pattern, pattern)
	}
	writeLegacyPage[legacyPushSchedule](c, query, "t.id", filter.PageNum, filter.PageSize, "legacy-push-tasks")
}

func LegacySavePushTask(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var task legacyPushSchedule
	if !decodeLegacyJSON(c, &task) {
		return
	}
	err := database.Transaction(func(tx *gorm.DB) error {
		fields := map[string]any{
			"customerid": user.CustomerID, "scope": task.Scope,
			"messagetype": task.MessageType, "payload": task.Payload, "comment": task.Comment,
			"deviceid": 0, "groupid": 0, "configurationid": 0,
		}
		for _, mask := range []struct {
			Name   string
			Raw    *string
			Length int
			Base   int
		}{
			{"min", task.Min, 60, 0}, {"hour", task.Hour, 24, 0}, {"day", task.Day, 31, 1},
			{"weekday", task.Weekday, 7, 1}, {"month", task.Month, 12, 1},
		} {
			bits, err := legacyPushScheduleMask(mask.Raw, mask.Length, mask.Base)
			if err != nil {
				return err
			}
			fields[mask.Name] = mask.Raw
			fields[mask.Name+"bit"] = gorm.Expr("CAST(? AS bit("+strconv.Itoa(mask.Length)+"))", bits)
		}
		switch task.Scope {
		case "device":
			device, err := legacyDeviceByNumber(tx, user, legacyOptionalText(task.DeviceNumber))
			if err != nil {
				return err
			}
			fields["deviceid"] = device.ID
		case "group":
			var group androidLookupItem
			if err := legacyGroupSearchQuery(tx, user, "").Select("g.id").Where("g.id = ?", task.GroupID).Take(&group).Error; err != nil {
				return err
			}
			fields["groupid"] = group.ID
		case "configuration":
			var configuration androidLookupItem
			if err := legacyConfigurationSearchQuery(tx, user, "").Select("cfg.id").Where("cfg.id = ?", task.ConfigurationID).Take(&configuration).Error; err != nil {
				return err
			}
			fields["configurationid"] = configuration.ID
		case "all":
		default:
			return errors.New("unknown push schedule scope")
		}
		query := tx.Table("plugin_push_schedule")
		if task.ID == 0 {
			return query.Create(fields).Error
		}
		return query.Where("id = ? AND customerid = ?", task.ID, user.CustomerID).Updates(fields).Error
	})
	writeLegacyConsoleMutation(c, err, "legacy-save-push-task")
}

func legacyPushScheduleMask(raw *string, length, base int) (string, error) {
	mask := strings.Join(strings.Fields(legacyOptionalText(raw)), "")
	if mask == "*" {
		return strings.Repeat("1", length), nil
	}
	bits := []byte(strings.Repeat("0", length))
	if step, ok := strings.CutPrefix(mask, "*/"); ok {
		value, err := strconv.ParseInt(step, 10, 32)
		if err != nil || value < 1 {
			return "", errors.New("invalid push schedule step")
		}
		for offset := int64(0); offset < int64(length); offset += value {
			bits[offset] = '1'
		}
	} else {
		value, err := strconv.Atoi(mask)
		if err != nil || value < base || value >= base+length {
			return "", errors.New("invalid push schedule value")
		}
		bits[value-base] = '1'
	}
	return string(bits), nil
}
