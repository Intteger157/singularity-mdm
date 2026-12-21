package handlers

import (
	"encoding/json"
	"errors"
	"strconv"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	errAndroidDuplicateEnrollment         = errors.New("Android device already enrolled")
	errAndroidConfigurationDeviceNotFound = errors.New("Android configuration device not found")
)

type androidEnrollmentOptions struct {
	Customer      *androidEnrollmentString   `json:"customer"`
	Configuration *androidEnrollmentString   `json:"configuration"`
	Groups        *[]androidEnrollmentString `json:"groups"`
}

// Jackson accepts numbers and booleans for string fields in the enrollment JSON.
type androidEnrollmentString string

func (value *androidEnrollmentString) UnmarshalJSON(raw []byte) error {
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		if len(raw) == 0 || raw[0] == '{' || raw[0] == '[' || raw[0] == '"' {
			return err
		}
		text = string(raw)
	}
	*value = androidEnrollmentString(text)
	return nil
}

type androidConfigurationDevice struct {
	ID              int
	Number          string
	CustomerID      int   `gorm:"column:customerid"`
	ConfigurationID int   `gorm:"column:configurationid"`
	LastUpdate      int64 `gorm:"column:lastupdate"`
	IMEI            *string
	Phone           *string
	Description     *string
	Custom1         *string
	Custom2         *string
	Custom3         *string
}

func prepareAndroidConfigurationDevice(tx *gorm.DB, number string, post bool, options *androidEnrollmentOptions, preventDuplicate bool) (androidConfigurationDevice, *string, error) {
	match, oldNumber, err := findAndroidSyncDeviceByNumber(tx, &number)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return androidConfigurationDevice{}, nil, err
	}
	byHardwareID := false
	if errors.Is(err, gorm.ErrRecordNotFound) {
		match, err = findAndroidSyncDeviceByHardwareID(tx, number)
		byHardwareID = err == nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if post {
			match, err = createAndroidEnrollmentDevice(tx, number, options)
		} else {
			match, err = createSingleTenantAndroidSyncDevice(tx, &number)
		}
	}
	var device androidConfigurationDevice
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return device, nil, errAndroidConfigurationDeviceNotFound
	}
	if err != nil {
		return device, nil, err
	}
	if err := tx.Table("devices").Where("id = ?", match.ID).Take(&device).Error; err != nil {
		return device, nil, err
	}
	if post && preventDuplicate && device.LastUpdate != 0 {
		return device, nil, errAndroidDuplicateEnrollment
	}
	var newNumber *string
	if oldNumber || byHardwareID {
		newNumber = &device.Number
	}
	err = tx.Exec(`UPDATE devices SET
		enrolltime = COALESCE(enrolltime, CAST(EXTRACT(EPOCH FROM statement_timestamp()) * 1000 AS bigint)),
		oldnumber = CASE WHEN ? THEN oldnumber ELSE NULL END
		WHERE id = ? AND (enrolltime IS NULL OR (NOT ? AND oldnumber IS NOT NULL))`, oldNumber, device.ID, oldNumber).Error
	return device, newNumber, err
}

func findAndroidSyncDeviceByHardwareID(tx *gorm.DB, number string) (androidSyncDevice, error) {
	var matches []androidSyncDevice
	err := androidSyncDeviceRows(tx).Where("imei = ? OR infojson ->> 'imei' = ? OR infojson ->> 'serial' = ?", number, number, number).
		Limit(2).Find(&matches).Error
	if err != nil {
		return androidSyncDevice{}, err
	}
	switch len(matches) {
	case 0:
		return androidSyncDevice{}, gorm.ErrRecordNotFound
	case 1:
		return matches[0], nil
	default:
		return androidSyncDevice{}, errors.New("multiple Android devices have the same hardware identifier")
	}
}

func createAndroidEnrollmentDevice(tx *gorm.DB, number string, options *androidEnrollmentOptions) (androidSyncDevice, error) {
	var device androidSyncDevice
	if options == nil {
		return device, errors.New("missing Android enrollment body")
	}
	multiTenant, err := isAndroidSyncMultiTenant(tx)
	if err != nil {
		return device, err
	}
	customerID := 1
	if multiTenant {
		if options.Customer == nil {
			return device, gorm.ErrRecordNotFound
		}
		var customer struct {
			ID          int
			DeviceLimit int `gorm:"column:devicelimit"`
		}
		// Serialize Go registrations for a tenant while checking its device limit.
		if err := tx.Table("customers").Select("id, devicelimit").Where("LOWER(name) = LOWER(?)", string(*options.Customer)).
			Clauses(clause.Locking{Strength: "NO KEY UPDATE"}).Take(&customer).Error; err != nil {
			return device, err
		}
		customerID = customer.ID
		// A request may have enrolled the same number while this transaction waited.
		if err := androidSyncDeviceRows(tx).Where("number = ?", number).Take(&device).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
			return device, err
		}
		if customer.DeviceLimit != 0 {
			var count int64
			if err := tx.Table("devices").Where("customerid = ?", customerID).Count(&count).Error; err != nil {
				return device, err
			}
			if count >= int64(customer.DeviceLimit) {
				return device, gorm.ErrRecordNotFound
			}
		}
	}
	settings, err := loadAndroidSyncCreationSettings(tx, customerID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return device, err
	}
	configID := settings.ConfigID
	if options.Configuration != nil {
		var config struct{ ID int }
		if err := tx.Table("configurations").Select("id").Where("qrcodekey = ? AND customerid = ?", string(*options.Configuration), customerID).
			Take(&config).Error; err != nil {
			return device, err
		}
		configID = &config.ID
	} else if !settings.Enabled {
		return device, gorm.ErrRecordNotFound
	}
	groupIDs, err := androidEnrollmentGroups(tx, customerID, options.Groups, settings.GroupID)
	if err != nil {
		return device, err
	}
	return insertAndroidSyncDevice(tx, &number, customerID, configID, groupIDs)
}

func androidEnrollmentGroups(tx *gorm.DB, customerID int, requested *[]androidEnrollmentString, defaultGroup *int) ([]int, error) {
	if requested == nil {
		if defaultGroup != nil {
			return []int{*defaultGroup}, nil
		}
		return nil, nil
	}
	var candidates []int
	for _, group := range *requested {
		if id, err := strconv.ParseInt(string(group), 10, 32); err == nil {
			candidates = append(candidates, int(id))
		}
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	var groups []int
	err := tx.Table("groups").Where("customerid = ? AND id IN ?", customerID, candidates).Pluck("id", &groups).Error
	return groups, err
}
