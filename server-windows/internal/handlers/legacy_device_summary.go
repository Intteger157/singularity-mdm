package handlers

import (
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type legacySummaryChartItem struct {
	Label  string `json:"stringAttr"`
	Index  int    `json:"intAttr"`
	Number int    `json:"number"`
}

type legacyDeviceSummaryCounts struct {
	Total    int
	Enrolled int
	Recent   int
	Online   int
	Idle     int
	Offline  int
	Success  int
	Mismatch int
	Failure  int
}

func LegacyDeviceSummary(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	now := time.Now()
	hourAgo := now.Add(-time.Hour).UnixMilli()
	fourHoursAgo := now.Add(-4 * time.Hour).UnixMilli()
	recent := now.Add(-30 * 24 * time.Hour).UnixMilli()
	query := func() *gorm.DB {
		return legacyDeviceScope(database, user).Joins("LEFT JOIN devicestatuses s ON s.deviceid = d.id")
	}
	const activityCounts = `
		COUNT(*) FILTER (WHERE d.lastupdate > ?) AS online,
		COUNT(*) FILTER (WHERE d.lastupdate > ? AND d.lastupdate < ?) AS idle,
		COUNT(*) FILTER (WHERE d.lastupdate > 0 AND d.lastupdate < ?) AS offline`
	var totals legacyDeviceSummaryCounts
	err := query().Select(`
		COUNT(*) AS total,
		COUNT(*) FILTER (WHERE d.enrolltime > 0) AS enrolled,
		COUNT(*) FILTER (WHERE d.enrolltime > ?) AS recent,
		COUNT(*) FILTER (WHERE d.enrolltime > 1 AND s.applicationsstatus = 'SUCCESS') AS success,
		COUNT(*) FILTER (WHERE d.enrolltime > 1 AND s.applicationsstatus = 'VERSION_MISMATCH') AS mismatch,
		COUNT(*) FILTER (WHERE d.enrolltime > 1 AND s.applicationsstatus = 'FAILURE') AS failure,
		`+activityCounts, recent, hourAgo, fourHoursAgo, hourAgo, hourAgo).Scan(&totals).Error
	if err != nil {
		legacyPublicResult(c, err, "legacy-device-summary")
		return
	}
	var top []struct {
		Name   string
		Counts legacyDeviceSummaryCounts `gorm:"embedded"`
	}
	err = query().Joins("JOIN configurations cfg ON cfg.id = d.configurationid AND cfg.customerid = d.customerid").
		Where("d.lastupdate > 0").
		Select(`cfg.name, COUNT(*) AS total,
			COUNT(*) FILTER (WHERE s.applicationsstatus = 'SUCCESS') AS success,
			COUNT(*) FILTER (WHERE s.applicationsstatus = 'VERSION_MISMATCH') AS mismatch,
			COUNT(*) FILTER (WHERE s.applicationsstatus = 'FAILURE') AS failure,
			`+activityCounts, hourAgo, fourHoursAgo, hourAgo, hourAgo).
		Group("cfg.id").Order("total DESC, cfg.id").Limit(5).Scan(&top).Error
	if err != nil {
		legacyPublicResult(c, err, "legacy-device-summary")
		return
	}
	names := make([]string, len(top))
	online, idle, offline := make([]int, len(top)), make([]int, len(top)), make([]int, len(top))
	success, mismatch, failure := make([]int, len(top)), make([]int, len(top)), make([]int, len(top))
	for i, config := range top {
		names[i] = config.Name
		online[i], idle[i], offline[i] = config.Counts.Online, config.Counts.Idle, config.Counts.Offline
		success[i], mismatch[i], failure[i] = config.Counts.Success, config.Counts.Mismatch, config.Counts.Failure
	}
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	monthly := make([]legacySummaryChartItem, 12)
	for i := range monthly {
		start := month.AddDate(0, i-11, 0)
		end := start.AddDate(0, 1, 0)
		var count int64
		err = query().Where("d.enrolltime >= ? AND d.enrolltime < ?", start.UnixMilli(), end.UnixMilli()).Count(&count).Error
		if err != nil {
			legacyPublicResult(c, err, "legacy-device-summary")
			return
		}
		monthly[i] = legacySummaryChartItem{Label: start.Format("01/06"), Number: int(count)}
	}
	legacyPublicData(c, gin.H{
		"devicesTotal": totals.Total, "devicesEnrolled": totals.Enrolled, "devicesEnrolledLastMonth": totals.Recent,
		"statusSummary": []legacySummaryChartItem{
			{Label: "green", Number: totals.Online}, {Label: "yellow", Number: totals.Idle}, {Label: "red", Number: totals.Offline},
		},
		"installSummary": []legacySummaryChartItem{
			{Label: "SUCCESS", Number: totals.Success}, {Label: "VERSION_MISMATCH", Number: totals.Mismatch},
			{Label: "FAILURE", Number: totals.Failure},
		},
		"devicesEnrolledMonthly": monthly, "topConfigs": names,
		"statusOnlineByConfig": online, "statusIdleByConfig": idle, "statusOfflineByConfig": offline,
		"appSuccessByConfig": success, "appMismatchByConfig": mismatch, "appFailureByConfig": failure,
	})
}
