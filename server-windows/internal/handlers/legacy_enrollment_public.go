package handlers

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	qrcode "github.com/skip2/go-qrcode"
	"gorm.io/gorm"
)

type LegacyProvisioning struct {
	BaseURL     string
	ContextPath string
	Directory   string
}

type legacyProvisioningConfig struct {
	ID                      int
	CustomerName            string
	MultiTenant             bool
	APKHash                 *string
	APKURL                  *string
	Package                 *string
	MainAppID               *int    `gorm:"column:mainappid"`
	EventReceivingComponent *string `gorm:"column:eventreceivingcomponent"`
	LauncherURL             *string `gorm:"column:launcherurl"`
	WifiSSID                *string `gorm:"column:wifissid"`
	WifiSecurityType        *string `gorm:"column:wifisecuritytype"`
	WifiPassword            *string `gorm:"column:wifipassword"`
	MobileEnrollment        bool    `gorm:"column:mobileenrollment"`
	EncryptDevice           bool    `gorm:"column:encryptdevice"`
	QRParameters            *string `gorm:"column:qrparameters"`
	AdminExtras             *string `gorm:"column:adminextras"`
	Locale                  string
}

func (settings LegacyProvisioning) QR(image bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		database := legacyRequestDB(c)
		base, err := url.Parse(settings.BaseURL)
		if database == nil || err != nil || base.Host == "" || (base.Scheme != "https" && base.Scheme != "http") {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.Header("Cache-Control", "no-store")
		var config legacyProvisioningConfig
		err = database.Raw(`SELECT cfg.id, cfg.mainappid, cfg.eventreceivingcomponent, cfg.launcherurl, cfg.wifissid,
			cfg.wifisecuritytype, cfg.wifipassword, cfg.mobileenrollment, cfg.encryptdevice, cfg.qrparameters, cfg.adminextras,
			c.name AS customer_name, EXISTS (SELECT 1 FROM customers WHERE id > 1) AS multi_tenant,
			v.apkhash AS apk_hash, v.url AS apk_url, a.pkg AS package,
			COALESCE((SELECT s.language FROM settings s WHERE s.customerid = cfg.customerid AND NOT s.usedefaultlanguage LIMIT 1), '') AS locale
			FROM configurations cfg JOIN customers c ON c.id = cfg.customerid
			LEFT JOIN applicationversions v ON v.id = cfg.mainappid
			LEFT JOIN applications a ON a.id = v.applicationid AND (a.customerid = cfg.customerid OR EXISTS (
				SELECT 1 FROM customers owner WHERE owner.id = a.customerid AND owner.master))
			WHERE cfg.qrcodekey = ?`, c.Param("id")).Scan(&config).Error
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		if config.ID == 0 {
			if image {
				c.Status(http.StatusOK)
			} else {
				c.Status(http.StatusInternalServerError)
			}
			return
		}
		baseURL := base.Scheme + "://" + base.Host
		contextPath := settings.ContextPath
		if contextPath == "" {
			contextPath = base.Path
		}
		bundle, err := legacyProvisioningExtras(c, baseURL, contextPath, config)
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		if !image {
			c.JSON(http.StatusOK, bundle)
			return
		}
		if config.MainAppID == nil || config.APKURL == nil || *config.APKURL == "" || config.Package == nil ||
			config.EventReceivingComponent == nil || *config.EventReceivingComponent == "" {
			c.Status(http.StatusOK)
			return
		}
		size := 250
		if param := c.Query("size"); param != "" {
			size, err = strconv.Atoi(param)
			if err != nil || size < 1 || size > 2000 {
				c.Status(http.StatusBadRequest)
				return
			}
		}
		apkURL, hash, err := settings.launcherDownload(database, base, config)
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		params := map[string]any{
			"android.app.extra.PROVISIONING_DEVICE_ADMIN_COMPONENT_NAME":            *config.Package + "/" + *config.EventReceivingComponent,
			"android.app.extra.PROVISIONING_DEVICE_ADMIN_PACKAGE_DOWNLOAD_LOCATION": strings.ReplaceAll(apkURL, " ", "%20"),
			"android.app.extra.PROVISIONING_DEVICE_ADMIN_PACKAGE_CHECKSUM":          hash,
			"android.app.extra.PROVISIONING_LEAVE_ALL_SYSTEM_APPS_ENABLED":          true,
		}
		if config.Locale == "en_US" || config.Locale == "ru_RU" {
			params["android.app.extra.PROVISIONING_LOCALE"] = config.Locale
		}
		if config.WifiSSID != nil && strings.TrimSpace(*config.WifiSSID) != "" {
			security := "WPA"
			if config.WifiSecurityType != nil && *config.WifiSecurityType != "" {
				security = *config.WifiSecurityType
			}
			params["android.app.extra.PROVISIONING_WIFI_SSID"] = strings.TrimSpace(*config.WifiSSID)
			params["android.app.extra.PROVISIONING_WIFI_SECURITY_TYPE"] = security
		}
		if config.WifiPassword != nil && strings.TrimSpace(*config.WifiPassword) != "" {
			params["android.app.extra.PROVISIONING_WIFI_PASSWORD"] = strings.TrimSpace(*config.WifiPassword)
		}
		if config.MobileEnrollment {
			params["android.app.extra.PROVISIONING_USE_MOBILE_DATA"] = true
		}
		if !config.EncryptDevice {
			params["android.app.extra.PROVISIONING_SKIP_ENCRYPTION"] = true
		}
		if err := mergeLegacyJSONFragment(params, config.QRParameters); err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		params["android.app.extra.PROVISIONING_ADMIN_EXTRAS_BUNDLE"] = bundle
		body, err := json.Marshal(params)
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		png, err := qrcode.Encode(string(body), qrcode.Low, size)
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.Data(http.StatusOK, "image/png", png)
	}
}

func legacyProvisioningExtras(c *gin.Context, baseURL, contextPath string, config legacyProvisioningConfig) (map[string]any, error) {
	if contextPath == "" {
		contextPath = strings.TrimPrefix(c.Request.URL.Path, "/")
		contextPath = strings.SplitN("/"+contextPath, "/rest/public/qr/", 2)[0]
	}
	bundle := map[string]any{"com.hmdm.BASE_URL": baseURL, "com.hmdm.SERVER_PROJECT": strings.Trim(contextPath, "/")}
	if deviceID := strings.TrimSpace(c.Query("deviceId")); deviceID != "" {
		bundle["com.hmdm.DEVICE_ID"] = deviceID
	}
	if c.Query("create") == "1" {
		bundle["com.hmdm.CONFIG"] = c.Param("id")
		if config.MultiTenant {
			bundle["com.hmdm.CUSTOMER"] = config.CustomerName
		}
	}
	if useID, exists := c.GetQuery("useId"); exists {
		bundle["com.hmdm.DEVICE_ID_USE"] = useID
	}
	if groups := c.QueryArray("group"); len(groups) > 0 {
		bundle["com.hmdm.GROUP"] = strings.Join(groups, ",")
	}
	return bundle, mergeLegacyJSONFragment(bundle, config.AdminExtras)
}

func mergeLegacyJSONFragment(fields map[string]any, fragment *string) error {
	if fragment == nil || strings.TrimSpace(*fragment) == "" {
		return nil
	}
	contents := strings.TrimSuffix(strings.TrimSpace(*fragment), ",")
	additional := make(map[string]json.RawMessage)
	if err := json.Unmarshal([]byte("{"+contents+"}"), &additional); err != nil {
		return err
	}
	for key, value := range additional {
		fields[key] = value
	}
	return nil
}

func (settings LegacyProvisioning) launcherDownload(database *gorm.DB, base *url.URL, config legacyProvisioningConfig) (string, string, error) {
	hash, err := settings.apkChecksum(database, base, config)
	if err != nil {
		return "", "", err
	}
	if config.LauncherURL == nil || *config.LauncherURL == "" || *config.LauncherURL == *config.APKURL {
		return *config.APKURL, hash, nil
	}

	// A local mirror must contain the selected version. Provisioning otherwise fails
	// on Android, and the launcher may have a different signer than the configured app.
	if name, local := localProvisioningAPK(base, *config.LauncherURL); local {
		mirrorHash, err := settings.apkFileChecksum(name)
		if err != nil {
			return "", "", err
		}
		if strings.TrimRight(mirrorHash, "=") != strings.TrimRight(hash, "=") {
			return "", "", errors.New("launcher URL does not match the selected main application APK")
		}
	}
	return *config.LauncherURL, hash, nil
}

func (settings LegacyProvisioning) apkChecksum(database *gorm.DB, base *url.URL, config legacyProvisioningConfig) (string, error) {
	if config.APKHash != nil && *config.APKHash != "" {
		return *config.APKHash, nil
	}
	name, local := localProvisioningAPK(base, *config.APKURL)
	if !local {
		return "", errors.New("external APK needs a stored checksum")
	}
	hash, err := settings.apkFileChecksum(name)
	if err != nil {
		return "", err
	}
	err = database.Exec("UPDATE applicationversions SET apkhash = ? WHERE id = ? AND url = ? AND (apkhash IS NULL OR apkhash = '')",
		hash, *config.MainAppID, *config.APKURL).Error
	return hash, err
}

func localProvisioningAPK(base *url.URL, address string) (string, bool) {
	apk, err := url.Parse(address)
	prefix := strings.TrimRight(base.Path, "/") + "/files/"
	if err != nil || apk.Scheme != base.Scheme || !strings.EqualFold(apk.Host, base.Host) || !strings.HasPrefix(apk.Path, prefix) {
		return "", false
	}
	return strings.TrimPrefix(apk.Path, prefix), true
}

func (settings LegacyProvisioning) apkFileChecksum(name string) (string, error) {
	if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:\x00") {
		return "", errors.New("invalid provisioning APK path")
	}
	root, err := os.OpenRoot(settings.Directory)
	if err != nil {
		return "", err
	}
	defer root.Close()
	file, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("APK is not a regular file")
	}
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(digest.Sum(nil)), nil
}

func LegacySaveUsageStats(c *gin.Context) {
	var stats struct {
		InstanceID    string
		WebVersion    *string
		Community     bool
		DevicesTotal  int
		DevicesOnline int
		CPUTotal      int
		CPUUsed       int
		RAMTotal      int
		RAMUsed       int
		Scheme        *string
		Arch          *string
		OS            *string
	}
	if !decodeLegacyJSON(c, &stats) {
		return
	}
	if stats.InstanceID == "" {
		c.Status(http.StatusBadRequest)
		return
	}
	database := legacyRequestDB(c)
	if database == nil {
		legacyPublicResult(c, errLegacyDatabaseUnavailable, "legacy-usage-stats")
		return
	}
	err := database.Exec(`INSERT INTO usagestats (instanceid, webversion, community, devicestotal, devicesonline, cputotal, cpuused, ramtotal, ramused, scheme, arch, os) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, stats.InstanceID, stats.WebVersion, stats.Community, stats.DevicesTotal, stats.DevicesOnline,
		stats.CPUTotal, stats.CPUUsed, stats.RAMTotal, stats.RAMUsed, stats.Scheme, stats.Arch, stats.OS).Error
	legacyPublicResult(c, err, "legacy-usage-stats")
}
