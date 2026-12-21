package handlers

import "gorm.io/gorm"

type androidConfigurationPluginFields struct {
	FactoryReset           bool    `json:"factoryReset,omitempty"`
	Reboot                 bool    `json:"reboot,omitempty"`
	Lock                   *bool   `json:"lock,omitempty"`
	LockMessage            *string `json:"lockMessage,omitempty"`
	PasswordReset          *string `json:"passwordReset,omitempty"`
	RemoteControlStart     bool    `json:"remoteControlStart,omitempty"`
	RemoteControlStop      bool    `json:"remoteControlStop,omitempty"`
	RemoteControlSessionID *string `json:"remoteControlSessionId,omitempty"`
	RemoteControlPassword  *string `json:"remoteControlPassword,omitempty"`
	RemoteControlServerURL string  `json:"remoteControlServerUrl,omitempty"`
	RemoteControlSecret    *string `json:"remoteControlSecret,omitempty"`
}

func loadAndroidConfigurationPlugins(tx *gorm.DB, device androidConfigurationDevice, fields *androidConfigurationPluginFields) error {
	var installed struct{ Reset, Remote bool }
	if err := tx.Raw(`SELECT to_regclass('plugin_devicereset_status') IS NOT NULL AS reset,
		to_regclass('plugin_deviceremote_session') IS NOT NULL
		AND to_regclass('plugin_deviceremote_settings') IS NOT NULL AS remote`).Scan(&installed).Error; err != nil {
		return err
	}
	if installed.Reset {
		var status struct {
			FactoryReset  bool `gorm:"column:factoryreset"`
			Reboot        bool
			Lock          bool
			LockMessage   *string `gorm:"column:lockmessage"`
			PasswordReset *string `gorm:"column:passwordreset"`
		}
		result := tx.Table("plugin_devicereset_status").Where("deviceid = ? AND customerid = ?", device.ID, device.CustomerID).Limit(1).Find(&status)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 0 {
			fields.FactoryReset, fields.Reboot, fields.Lock = status.FactoryReset, status.Reboot, &status.Lock
			if status.Lock && status.LockMessage != nil && !androidConfigurationBlank(*status.LockMessage) {
				fields.LockMessage = status.LockMessage
			}
			if status.PasswordReset != nil && !androidConfigurationBlank(*status.PasswordReset) {
				fields.PasswordReset = status.PasswordReset
			}
		}
	}
	if !installed.Remote {
		return nil
	}
	var session struct {
		ID       *string `gorm:"column:sessionid"`
		Password *string
		Status   string
		URL      *string `gorm:"column:serverurl"`
		Secret   *string `gorm:"column:serversecret"`
	}
	if err := tx.Raw(`SELECT s.sessionid, s.password, s.status, c.serverurl, c.serversecret
		FROM plugin_deviceremote_session s LEFT JOIN plugin_deviceremote_settings c ON c.customerid = s.customerid
		WHERE s.deviceid = ? AND s.customerid = ?`, device.ID, device.CustomerID).Scan(&session).Error; err != nil {
		return err
	}
	if session.ID == nil {
		return nil
	}
	switch session.Status {
	case "pending":
		if session.URL != nil && !androidConfigurationBlank(*session.URL) {
			fields.RemoteControlStart = true
			fields.RemoteControlSessionID, fields.RemoteControlPassword = session.ID, session.Password
			fields.RemoteControlServerURL = normalizeAndroidRemoteURL(*session.URL)
			fields.RemoteControlSecret = session.Secret
		}
	case "stopped":
		fields.RemoteControlStop = true
	}
	return nil
}
