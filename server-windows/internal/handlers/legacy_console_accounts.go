package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type legacyCustomer struct {
	ID                    int     `json:"id"`
	Name                  string  `json:"name"`
	Email                 *string `json:"email"`
	Description           *string `json:"description"`
	FilesDir              *string `json:"filesDir" gorm:"column:filesdir"`
	Master                bool    `json:"master"`
	Prefix                *string `json:"prefix"`
	DeviceConfigurationID *int    `json:"deviceConfigurationId" gorm:"-"`
	LastLoginTime         *int64  `json:"lastLoginTime" gorm:"column:lastlogintime"`
	RegistrationTime      *int64  `json:"registrationTime" gorm:"column:registrationtime"`
	CopyDesign            bool    `json:"copyDesign" gorm:"-"`
	ConfigurationIDs      []int   `json:"configurationIds" gorm:"-"`
	ExpiryTime            *int64  `json:"expiryTime" gorm:"column:expirytime"`
	DeviceLimit           int     `json:"deviceLimit" gorm:"column:devicelimit"`
	SizeLimit             int     `json:"sizeLimit" gorm:"column:sizelimit"`
	AccountType           int     `json:"accountType" gorm:"column:accounttype"`
	CustomerStatus        *string `json:"customerStatus" gorm:"column:customerstatus"`
	FirstName             *string `json:"firstName" gorm:"column:firstname"`
	LastName              *string `json:"lastName" gorm:"column:lastname"`
	Language              *string `json:"language"`
	InactiveState         int     `json:"inactiveState" gorm:"column:inactivestate"`
	PauseState            int     `json:"pauseState" gorm:"column:pausestate"`
	AbandonState          int     `json:"abandonState" gorm:"column:abandonstate"`
	SignupStatus          *string `json:"signupStatus" gorm:"column:signupstatus"`
}

type legacyCustomerSearch struct {
	CurrentPage    int
	PageSize       int
	SearchValue    *string
	SortValue      string
	SortDirection  string
	AccountType    *int
	CustomerStatus *string
}

func LegacyCustomerSearch(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	if !user.SuperAdmin {
		androidSyncResponse(c, "error.permission.denied")
		return
	}
	query := database.Table("customers").Where("NOT master")
	if c.Request.Method == http.MethodGet {
		if value := c.Param("value"); value != "" {
			pattern := "%" + value + "%"
			query = query.Where("(name ILIKE ? OR description ILIKE ?)", pattern, pattern)
		}
		writeLegacyLookupRows[legacyCustomer](c, query.Order("name"), "legacy-customers")
		return
	}
	var filter legacyCustomerSearch
	if !decodeLegacyJSON(c, &filter) {
		return
	}
	if filter.SearchValue != nil {
		pattern := "%" + *filter.SearchValue + "%"
		query = query.Where("(name ILIKE ? OR description ILIKE ?)", pattern, pattern)
	}
	if filter.AccountType != nil {
		query = query.Where("accounttype = ?", *filter.AccountType)
	}
	if filter.CustomerStatus != nil {
		query = query.Where("(customerstatus = ? OR (customerstatus IS NULL AND ? = 'customer.new'))",
			*filter.CustomerStatus, *filter.CustomerStatus)
	}
	order := "name"
	switch filter.SortValue {
	case "registrationTime", "lastLoginTime", "expiryTime":
		order = strings.ToLower(filter.SortValue)
	}
	if strings.EqualFold(filter.SortDirection, "desc") && order != "name" {
		order += " DESC NULLS LAST"
	}
	writeLegacyPage[legacyCustomer](c, query, order+", id", filter.CurrentPage, filter.PageSize, "legacy-customers")
}

func LegacyCustomerDetails(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	if !user.SuperAdmin {
		androidSyncResponse(c, "error.permission.denied")
		return
	}
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	var customer legacyCustomer
	err := database.Table("customers").Where("id = ?", id).Take(&customer).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		legacyPublicData(c, nil)
	case err != nil:
		legacyPublicResult(c, err, "legacy-customer-details")
	default:
		legacyPublicData(c, customer)
	}
}

func LegacyConsoleUsers(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	customerID := user.CustomerID
	editable := c.Param("customerId") == ""
	if !editable {
		if !user.SuperAdmin {
			androidSyncResponse(c, "error.permission.denied")
			return
		}
		var ok bool
		customerID, ok = parseLegacyRouteID(c, "customerId")
		if !ok {
			return
		}
	}
	query := legacyCurrentUserQuery(database).Where("u.customerid = ?", customerID).Order("u.id")
	if filter := c.Query("filter"); filter != "" && editable {
		pattern := "%" + filter + "%"
		query = query.Where("(u.name ILIKE ? OR u.login ILIKE ? OR u.email ILIKE ?)", pattern, pattern, pattern)
	}
	var rows []legacyCurrentUserRow
	if err := query.Find(&rows).Error; err != nil {
		legacyPublicResult(c, err, "legacy-console-users")
		return
	}
	users := make([]any, 0, len(rows))
	for _, row := range rows {
		users = append(users, row.profileResponse(editable && int(row.ID) != user.ID))
	}
	legacyPublicData(c, users)
}

func LegacyConsoleUserDetails(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		database, user, ok := authenticateLegacyConsole(c, jwtSecret, "settings")
		if ok {
			c.Header("Cache-Control", "no-store")
			writeLegacyConsoleUserDetails(c, database, user)
		}
	}
}

func writeLegacyConsoleUserDetails(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	if id != user.ID && !user.Allowed {
		androidSyncResponse(c, "error.permission.denied")
		return
	}
	var row legacyCurrentUserRow
	err := legacyCurrentUserQuery(database).Where("u.id = ? AND u.customerid = ?", id, user.CustomerID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		androidSyncResponse(c, "error.notfound.object")
		return
	}
	if err != nil {
		legacyPublicResult(c, err, "legacy-console-user")
		return
	}
	legacyPublicData(c, row.response())
}

func decodeLegacyJSON(c *gin.Context, value any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<20)
	if err := c.ShouldBindJSON(value); err != nil {
		c.Status(http.StatusBadRequest)
		return false
	}
	return true
}

func writeLegacyPage[T any](c *gin.Context, query *gorm.DB, order string, page, size int, route string) {
	if page < 1 || size < 0 || size > 10000 || page > 1000000 {
		c.Status(http.StatusBadRequest)
		return
	}
	items := make([]T, 0)
	var total int64
	if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		legacyPublicResult(c, err, route)
		return
	}
	if size > 0 {
		err := query.Order(order).Offset((page - 1) * size).Limit(size).Find(&items).Error
		if err != nil {
			legacyPublicResult(c, err, route)
			return
		}
	}
	legacyPublicData(c, gin.H{"items": items, "totalItemsCount": total})
}
