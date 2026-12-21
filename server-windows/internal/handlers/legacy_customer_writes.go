package handlers

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/legacymarketing"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type LegacyCustomerWrites struct {
	Directory      string
	OrgAdminRoleID int
	Mailchimp      *legacymarketing.Client
	BaseURL        string
}

type legacyCustomerWrite struct {
	ID, AccountType, DeviceLimit, SizeLimit, DeviceConfigurationID int
	InactiveState, PauseState, AbandonState                        int
	Name, Prefix, Email, FirstName, LastName, Language             string
	Description, CustomerStatus, SignupStatus, SignupToken         string
	ExpiryTime                                                     *int64
	CopyDesign                                                     bool
	ConfigurationIDs                                               []int
}

func (input legacyCustomerWrite) values() map[string]any {
	return map[string]any{
		"name": input.Name, "email": input.Email, "firstname": input.FirstName, "lastname": input.LastName,
		"description": input.Description, "language": input.Language, "accounttype": input.AccountType,
		"expirytime": input.ExpiryTime, "devicelimit": input.DeviceLimit, "sizelimit": input.SizeLimit,
		"customerstatus": input.CustomerStatus, "inactivestate": input.InactiveState,
		"pausestate": input.PauseState, "abandonstate": input.AbandonState,
		"signupstatus": input.SignupStatus, "signuptoken": input.SignupToken,
	}
}

func legacyCustomerAdminName(input legacyCustomerWrite) string {
	name := strings.TrimSpace(input.FirstName + " " + input.LastName)
	if name == "" {
		return input.Name
	}
	return name
}

func legacyCustomerLogin(name string) string {
	letters := strings.NewReplacer(
		"а", "a", "б", "b", "в", "v", "г", "g", "д", "d", "е", "e", "ё", "e", "ж", "zh",
		"з", "z", "и", "i", "й", "i", "к", "k", "л", "l", "м", "m", "н", "n", "о", "o",
		"п", "p", "р", "r", "с", "s", "т", "t", "у", "u", "ф", "f", "х", "kh", "ц", "ts",
		"ч", "ch", "ш", "sh", "щ", "shch", "ъ", "ie", "ы", "y", "ь", "-", "э", "e", "ю", "yu", "я", "ya", " ", "_",
	)
	return letters.Replace(strings.ToLower(name))
}

func lockLegacyCustomerDirectory(tx *gorm.DB) error {
	return tx.Exec("LOCK TABLE customers IN SHARE ROW EXCLUSIVE MODE").Error
}

func checkLegacyCustomerWrite(tx *gorm.DB, input legacyCustomerWrite, login string) error {
	if strings.TrimSpace(input.Name) == "" || len(input.Name) > 50 || len(input.Email) > 50 ||
		input.DeviceLimit < 0 || input.SizeLimit < 0 || input.AccountType < 0 || input.AccountType > 3 {
		return legacyRejection("error.internal.server")
	}
	var exists bool
	err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM customers WHERE id <> ? AND LOWER(name) = LOWER(?))
		OR EXISTS (SELECT 1 FROM users WHERE customerid <> ? AND LOWER(login) = LOWER(?))`,
		input.ID, input.Name, input.ID, login).Row().Scan(&exists)
	if err != nil {
		return err
	}
	if exists {
		return legacyRejection("error.duplicate.customer.name")
	}
	if input.Email != "" {
		err = tx.Raw(`SELECT EXISTS (SELECT 1 FROM customers WHERE id <> ? AND LOWER(email) = LOWER(?))
			OR EXISTS (SELECT 1 FROM users WHERE customerid <> ? AND LOWER(email) = LOWER(?))`,
			input.ID, input.Email, input.ID, input.Email).Row().Scan(&exists)
		if err != nil {
			return err
		}
		if exists {
			return legacyRejection("error.duplicate.email")
		}
	}
	return nil
}

func (customers LegacyCustomerWrites) Save(c *gin.Context, database *gorm.DB, actor legacyConsoleAccount) {
	if !actor.SuperAdmin {
		androidSyncResponse(c, "error.permission.denied")
		return
	}
	var input legacyCustomerWrite
	if !decodeLegacyJSON(c, &input) {
		return
	}
	input.Name, input.Email = strings.TrimSpace(input.Name), strings.TrimSpace(input.Email)
	login := legacyCustomerLogin(input.Name)
	root, err := os.OpenRoot(customers.Directory)
	if err != nil {
		writeLegacyAction(c, err, "legacy-customer-save")
		return
	}
	defer root.Close()
	var password, directory string
	err = database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyCustomerDirectory(tx); err != nil {
			return err
		}
		if err := checkLegacyCustomerWrite(tx, input, login); err != nil {
			return err
		}
		if input.ID == 0 {
			var settings legacyConsoleSettings
			if err := tx.Table("settings").Where("customerid = ?", actor.CustomerID).Limit(1).Find(&settings).Error; err != nil {
				return err
			}
			directory = uuid.NewString()
			length := settings.PasswordLength
			if length < 16 {
				length = 16
			}
			if length > 128 {
				length = 128
			}
			// Include all character classes accepted by the Java password form.
			password = (rand.Text() + rand.Text() + rand.Text() + rand.Text() + rand.Text())[:length-4] + "aZ9!"
			hash := md5.Sum([]byte(password))
			id, err := customers.create(tx, root, &input, actor.CustomerID, directory, login, hex.EncodeToString(hash[:]), settings.PasswordReset)
			if err != nil {
				return err
			}
			input.ID = id
		} else {
			var original struct {
				Email  *string
				Master bool
			}
			if err := tx.Table("customers").Where("id = ?", input.ID).
				Clauses(clause.Locking{Strength: "UPDATE"}).Take(&original).Error; err != nil {
				return err
			}
			if original.Master {
				return errLegacyConsoleScope
			}
			if original.Email != nil && *original.Email != "" {
				if err := tx.Exec(`UPDATE users SET login = ?, name = ?, email = ? WHERE id = (
					SELECT id FROM users WHERE customerid = ? AND LOWER(email) = LOWER(?) AND userroleid = ? ORDER BY id LIMIT 1)`,
					login, legacyCustomerAdminName(input), input.Email, input.ID, *original.Email, customers.OrgAdminRoleID).Error; err != nil {
					return err
				}
			}
			if err := tx.Table("customers").Where("id = ? AND NOT master", input.ID).Updates(input.values()).Error; err != nil {
				return err
			}
		}
		return auditLegacyConsoleMutation(c, tx, actor, "update.customer", gin.H{"id": input.ID, "name": input.Name})
	})
	if err != nil {
		if directory != "" {
			_ = root.Remove(directory)
		}
		writeLegacyAction(c, err, "legacy-customer-save")
		return
	}
	if password != "" {
		customers.subscribe(c.Request.Context(), input, "cloud_demo")
		legacyPublicData(c, gin.H{"adminCredentials": login + "/" + password})
	} else {
		legacyPublicData(c, nil)
	}
}

func (customers LegacyCustomerWrites) subscribe(ctx context.Context, input legacyCustomerWrite, source string) {
	customers.Mailchimp.Subscribe(ctx, legacymarketing.Contact{
		Email: input.Email, FirstName: input.FirstName, LastName: input.LastName,
		Account: input.Name, Language: input.Language,
	}, customers.BaseURL, source)
}

func (customers LegacyCustomerWrites) create(tx *gorm.DB, root *os.Root, input *legacyCustomerWrite, sourceID int,
	directory, login, passwordMD5 string, reset bool) (int, error) {
	if input.Prefix == "" {
		input.Prefix = login
	}
	var prefixUsed bool
	if err := tx.Raw("SELECT EXISTS (SELECT 1 FROM customers WHERE LOWER(prefix) = LOWER(?))", input.Prefix).Row().Scan(&prefixUsed); err != nil {
		return 0, err
	}
	if prefixUsed || len(input.Prefix) > 97 {
		return 0, legacyRejection("error.duplicate.device")
	}
	if err := root.Mkdir(directory, 0755); err != nil {
		return 0, err
	}
	values := input.values()
	values["filesdir"], values["master"], values["prefix"] = directory, false, input.Prefix
	values["registrationtime"] = time.Now().UnixMilli()
	id, err := insertLegacyRow(tx, "customers", values)
	if err != nil {
		return 0, err
	}
	account := map[string]any{
		"customerid": id, "login": login, "name": legacyCustomerAdminName(*input), "email": input.Email,
		"userroleid": customers.OrgAdminRoleID, "alldevicesavailable": true, "allconfigavailable": true,
	}
	if err := legacySetPasswordColumns(account, passwordMD5, reset); err != nil {
		return 0, err
	}
	if err := tx.Table("users").Create(&account).Error; err != nil {
		return 0, err
	}
	if input.CopyDesign {
		err = tx.Exec(`INSERT INTO settings (customerid, backgroundcolor, backgroundimageurl,
			desktopheader, desktopheadertemplate, iconsize, textcolor)
			SELECT ?, backgroundcolor, backgroundimageurl, desktopheader, desktopheadertemplate, iconsize, textcolor
			FROM settings WHERE customerid = ?`, id, sourceID).Error
	} else {
		err = tx.Exec("INSERT INTO settings (customerid) VALUES (?)", id).Error
	}
	if err != nil {
		return 0, err
	}
	configs := map[int]int{}
	for _, source := range input.ConfigurationIDs {
		if _, ok := configs[source]; ok {
			continue
		}
		copyID, err := copyLegacyCustomerConfiguration(tx, id, sourceID, source)
		if err != nil {
			return 0, err
		}
		configs[source] = copyID
	}
	if input.DeviceConfigurationID > 0 {
		config, ok := configs[input.DeviceConfigurationID]
		if !ok {
			return 0, errLegacyConsoleScope
		}
		for i := 1; i <= 3; i++ {
			err := tx.Exec("INSERT INTO devices (customerid, configurationid, number, lastupdate) VALUES (?, ?, ?, 0)",
				id, config, fmt.Sprintf("%s%03d", input.Prefix, i)).Error
			if err != nil {
				return 0, err
			}
		}
	}
	if err := initializeLegacyCustomerPlugins(tx, sourceID, id); err != nil {
		return 0, err
	}
	return id, nil
}

func initializeLegacyCustomerPlugins(tx *gorm.DB, sourceID, id int) error {
	for _, plugin := range []struct{ table, sql string }{
		{"pluginsdisabled", "INSERT INTO pluginsdisabled (customerid, pluginid) SELECT ?, pluginid FROM pluginsdisabled WHERE customerid = ?"},
		{"plugin_deviceinfo_settings", "INSERT INTO plugin_deviceinfo_settings (customerid, intervalmins, datapreserveperiod, senddata) SELECT ?, 15, 30, true WHERE ? > 0"},
		{"plugin_devicelog_settings", "INSERT INTO plugin_devicelog_settings (customerid, logspreserveperiod) SELECT ?, logspreserveperiod FROM plugin_devicelog_settings WHERE customerid = ?"},
	} {
		var installed bool
		if err := tx.Raw("SELECT to_regclass(?) IS NOT NULL", plugin.table).Row().Scan(&installed); err != nil {
			return err
		}
		if installed {
			if err := tx.Exec(plugin.sql, id, sourceID).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func copyLegacyCustomerConfiguration(tx *gorm.DB, customerID, sourceCustomerID, id int) (int, error) {
	var config legacyConfigurationSearchRow
	if err := tx.Table("configurations").Where("id = ? AND customerid = ?", id, sourceCustomerID).Take(&config).Error; err != nil {
		return 0, err
	}
	for _, ref := range []**int{&config.MainAppID, &config.ContentAppID} {
		if *ref == nil {
			continue
		}
		var common bool
		if err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM applicationversions v JOIN applications a ON a.id = v.applicationid
			JOIN customers owner ON owner.id = a.customerid WHERE v.id = ? AND owner.master)`, **ref).Row().Scan(&common); err != nil {
			return 0, err
		}
		if !common {
			*ref = nil
		}
	}
	values := legacyConfigurationColumns(config)
	values["customerid"], values["type"] = customerID, config.Type
	values["qrcodekey"] = strings.ReplaceAll(uuid.NewString(), "-", "")
	copyID, err := insertLegacyRow(tx, "configurations", values)
	if err != nil {
		return 0, err
	}
	if err := tx.Exec(`INSERT INTO configurationapplications (configurationid, applicationid, applicationversionid,
		remove, showicon, action, screenorder, keycode, bottom, longtap)
		SELECT ?, ca.applicationid, ca.applicationversionid, ca.remove, ca.showicon, ca.action,
			ca.screenorder, ca.keycode, ca.bottom, ca.longtap
		FROM configurationapplications ca JOIN applications a ON a.id = ca.applicationid
		JOIN customers owner ON owner.id = a.customerid WHERE ca.configurationid = ? AND owner.master`, copyID, id).Error; err != nil {
		return 0, err
	}
	err = tx.Exec(`INSERT INTO configurationapplicationsettings (extrefid, applicationid, name, type, value, comment, readonly, lastupdate, variable)
		SELECT ?, s.applicationid, s.name, s.type, s.value, s.comment, s.readonly, s.lastupdate, s.variable
		FROM configurationapplicationsettings s JOIN applications a ON a.id = s.applicationid
		JOIN customers owner ON owner.id = a.customerid WHERE s.extrefid = ? AND owner.master`, copyID, id).Error
	return copyID, err
}

func (customers LegacyCustomerWrites) Delete(c *gin.Context, database *gorm.DB, actor legacyConsoleAccount) {
	if !actor.SuperAdmin {
		androidSyncResponse(c, "error.permission.denied")
		return
	}
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	root, err := os.OpenRoot(customers.Directory)
	if err != nil {
		writeLegacyAction(c, err, "legacy-customer-delete")
		return
	}
	defer root.Close()
	var directory, moved string
	err = database.Transaction(func(tx *gorm.DB) error {
		var customer struct {
			FilesDir string `gorm:"column:filesdir"`
			Master   bool
		}
		err := tx.Table("customers").Select("filesdir, master").Where("id = ?", id).
			Clauses(clause.Locking{Strength: "UPDATE"}).Take(&customer).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || customer.Master {
			return nil
		}
		if err != nil {
			return err
		}
		directory = customer.FilesDir
		if directory != "" {
			if !validLegacyStoredPath(directory) || strings.Contains(directory, "/") {
				return errLegacyConsoleScope
			}
			info, err := root.Lstat(directory)
			if err == nil {
				if !info.IsDir() {
					return errLegacyConsoleScope
				}
				name := ".hmdm-customer-" + uuid.NewString()
				if err := root.Rename(directory, name); err != nil {
					return err
				}
				moved = name
			} else if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		if err := auditLegacyConsoleMutation(c, tx, actor, "remove.customer", gin.H{"id": id}); err != nil {
			return err
		}
		return tx.Exec("DELETE FROM customers WHERE id = ? AND NOT master", id).Error
	})
	if moved != "" {
		if err != nil {
			err = errors.Join(err, root.Rename(moved, directory))
		} else if cleanup := root.RemoveAll(moved); cleanup != nil {
			// The tenant is already removed. Leave its inaccessible files
			// under the quarantine name for the operator to recover.
			c.Error(cleanup)
		}
	}
	writeLegacyAction(c, err, "legacy-customer-delete")
}
