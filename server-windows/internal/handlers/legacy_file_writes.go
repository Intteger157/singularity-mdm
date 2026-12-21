package handlers

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const legacyUploadLimit = 256 << 20

type LegacyFileWrites struct {
	LegacyConsoleFiles
	TempDir string
}

type legacyFileInput struct {
	ID               int
	FilePath         *string
	Description      *string
	UploadTime       int64
	DevicePath       *string
	External         bool
	ExternalURL      *string
	ReplaceVariables bool
	TmpPath          string
}

func (files LegacyFileWrites) ensureCustomerRoot(customer legacyFileCustomerRow) (*os.Root, error) {
	if directory := customer.directory(); directory != "" {
		if !validLegacyFileName(directory) {
			return nil, fs.ErrPermission
		}
		root, err := os.OpenRoot(files.Directory)
		if err != nil {
			return nil, err
		}
		defer root.Close()
		if err := root.MkdirAll(directory, 0755); err != nil {
			return nil, err
		}
	}
	return files.customerRoot(customer)
}

func openLegacyMultipart(c *gin.Context, limit int64) (io.ReadCloser, string, error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	parts, err := c.Request.MultipartReader()
	if err != nil {
		return nil, "", err
	}
	for {
		part, err := parts.NextRawPart()
		if err != nil {
			return nil, "", err
		}
		if part.FormName() != "file" {
			part.Close()
			continue
		}
		_, disposition, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		name := disposition["filename"]
		if err != nil || !validLegacyStoredPath(name) || path.Base(name) != name {
			part.Close()
			return nil, "", fs.ErrInvalid
		}
		return part, name, nil
	}
}

func validLegacyStoredPath(name string) bool {
	return validLegacyFileName(name) && len(name) <= 1024 && !strings.HasPrefix(path.Base(name), ".hmdm-")
}

func checkLegacyStoredPath(database *gorm.DB, user legacyConsoleAccount, customer legacyFileCustomerRow, name string) error {
	if !validLegacyStoredPath(name) {
		return errLegacyConsoleScope
	}
	if customer.directory() != "" || customer.SingleCustomer {
		return nil
	}
	var overlaps bool
	err := database.Raw(`SELECT EXISTS (SELECT 1 FROM customers WHERE id <> ? AND NULLIF(filesdir, '') IS NOT NULL
		AND (filesdir = ? OR strpos(?, filesdir || '/') = 1))`, user.CustomerID, name, name).Row().Scan(&overlaps)
	if err == nil && overlaps {
		return errLegacyConsoleScope
	}
	return err
}

func (files LegacyFileWrites) uploadRoot(user legacyConsoleAccount) (*os.Root, error) {
	if err := os.MkdirAll(files.TempDir, 0700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(files.TempDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	directory := strconv.Itoa(user.CustomerID) + "/" + strconv.Itoa(user.ID)
	if err := root.MkdirAll(directory, 0700); err != nil {
		return nil, err
	}
	return root.OpenRoot(directory)
}

func (files LegacyFileWrites) UploadRaw(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	files.upload(c, database, user, false)
}

func (files LegacyFileWrites) UploadApplication(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	files.upload(c, database, user, true)
}

func (files LegacyFileWrites) upload(c *gin.Context, database *gorm.DB, user legacyConsoleAccount, inspectAPK bool) {
	input, name, err := openLegacyMultipart(c, legacyUploadLimit)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	defer input.Close()
	root, err := files.uploadRoot(user)
	if err != nil {
		writeLegacyAction(c, err, "legacy-raw-upload")
		return
	}
	defer root.Close()
	token := uuid.NewString()
	if err := root.Mkdir(token, 0700); err != nil {
		writeLegacyAction(c, err, "legacy-raw-upload")
		return
	}
	stored := token + "/" + name
	length, err := copyLegacyFile(root, stored, input, 0600)
	if err == nil {
		err = files.checkFileQuota(database, user, length)
	}
	result := gin.H{"name": name, "serverPath": stored, "fileDetails": nil, "exists": false, "complete": false, "application": nil}
	if err == nil && inspectAPK && isLegacyAPK(name) {
		err = legacyInspectApplicationUpload(database, user, root, stored, result)
	}
	if err != nil {
		_ = root.Remove(stored)
		_ = root.Remove(token)
		writeLegacyAction(c, err, "legacy-raw-upload")
		return
	}
	legacyPublicData(c, result)
}

func copyLegacyFile(root *os.Root, name string, input io.Reader, mode fs.FileMode) (int64, error) {
	output, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return 0, err
	}
	length, copyErr := io.Copy(output, input)
	err = errors.Join(copyErr, output.Close())
	if err != nil {
		_ = root.Remove(name)
	}
	return length, err
}

func (files LegacyFileWrites) checkFileQuota(database *gorm.DB, user legacyConsoleAccount, added int64) error {
	customer, err := legacyFileCustomer(database, user)
	if err != nil || customer.Master || customer.SingleCustomer || customer.SizeLimit <= 0 {
		return err
	}
	root, err := files.customerRoot(customer)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if root != nil {
		defer root.Close()
		err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
			if err != nil || !entry.Type().IsRegular() {
				return err
			}
			info, err := entry.Info()
			if err == nil {
				added += info.Size()
			}
			return err
		})
		if err != nil {
			return err
		}
	}
	if added/(1<<20) > int64(customer.SizeLimit) {
		return legacyRejection("error.size.limit.exceeded")
	}
	return nil
}

func (files LegacyFileWrites) OpenUpload(user legacyConsoleAccount, token string) (*os.File, error) {
	if !validLegacyStoredPath(token) || strings.Count(token, "/") != 1 {
		return nil, fs.ErrPermission
	}
	if _, err := uuid.Parse(path.Dir(token)); err != nil {
		return nil, fs.ErrPermission
	}
	root, err := files.uploadRoot(user)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return openLegacyRegular(root, token)
}

func openLegacyRegular(root *os.Root, name string) (*os.File, error) {
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		file.Close()
		return nil, fs.ErrInvalid
	}
	return file, nil
}

func legacyResponseDownload(c *gin.Context, name string, file *os.File) {
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(name)}))
	c.Header("Content-Type", "application/octet-stream")
	c.Header("X-Content-Type-Options", "nosniff")
	http.ServeContent(c.Writer, c.Request, name, info.ModTime(), file)
}

func legacyFileRouteName(c *gin.Context) string {
	name, err := url.PathUnescape(path.Base(c.Request.URL.EscapedPath()))
	if err != nil {
		return ""
	}
	return name
}

func (files LegacyFileWrites) Download(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	name := legacyFileRouteName(c)
	if !validLegacyStoredPath(name) {
		c.Status(http.StatusNotFound)
		return
	}
	if file, err := files.OpenUpload(user, name); err == nil {
		legacyResponseDownload(c, name, file)
		return
	}
	var saved legacyConsoleFile
	err := database.Table("uploadedfiles").Where("customerid = ? AND filepath = ? AND NOT external", user.CustomerID, name).Take(&saved).Error
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	customer, err := legacyFileCustomer(database, user)
	if err != nil || checkLegacyStoredPath(database, user, customer, name) != nil {
		c.Status(http.StatusNotFound)
		return
	}
	root, err := files.customerRoot(customer)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer root.Close()
	file, err := openLegacyRegular(root, name)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	legacyResponseDownload(c, name, file)
}

type legacyFileMutation struct {
	root    *os.Root
	undo    []func()
	cleanup []func()
}

func (change *legacyFileMutation) finish(committed bool) {
	defer change.root.Close()
	if committed {
		for _, action := range change.cleanup {
			action()
		}
		return
	}
	for i := len(change.undo) - 1; i >= 0; i-- {
		change.undo[i]()
	}
}

func (change *legacyFileMutation) stash(name string) error {
	info, err := change.root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fs.ErrInvalid
	}
	backup := path.Join(path.Dir(name), ".hmdm-backup-"+uuid.NewString())
	if err := change.root.Rename(name, backup); err != nil {
		return err
	}
	change.undo = append(change.undo, func() {
		if err := change.root.Rename(backup, name); err != nil {
			log.Print("[legacy-files] could not restore file after rollback")
		}
	})
	change.cleanup = append(change.cleanup, func() { _ = change.root.Remove(backup) })
	return nil
}

func (change *legacyFileMutation) install(name string, input io.Reader, replace bool) error {
	if err := change.root.MkdirAll(path.Dir(name), 0755); err != nil {
		return err
	}
	if replace {
		if err := change.stash(name); err != nil {
			return err
		}
	}
	temp := path.Join(path.Dir(name), ".hmdm-write-"+uuid.NewString())
	if _, err := copyLegacyFile(change.root, temp, input, 0644); err != nil {
		return err
	}
	defer change.root.Remove(temp)
	// Link publishes the completed file without replacing an existing path.
	if err := change.root.Link(temp, name); err != nil {
		return err
	}
	change.undo = append(change.undo, func() { _ = change.root.Remove(name) })
	return nil
}

func legacyFileStorageColumns(input legacyFileInput) map[string]any {
	return map[string]any{"filepath": input.FilePath, "description": input.Description, "uploadtime": input.UploadTime,
		"devicepath": input.DevicePath, "external": input.External, "externalurl": input.ExternalURL, "replacevariables": input.ReplaceVariables}
}

func (files LegacyFileWrites) Update(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var input legacyFileInput
	if !decodeLegacyJSON(c, &input) {
		return
	}
	var customer legacyFileCustomerRow
	var change *legacyFileMutation
	created := input.ID == 0
	err := database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
			return err
		}
		var err error
		customer, err = legacyFileCustomer(tx, user)
		if err != nil {
			return err
		}
		var old legacyConsoleFile
		if !created {
			err := tx.Table("uploadedfiles").Where("id = ? AND customerid = ?", input.ID, user.CustomerID).
				Clauses(clause.Locking{Strength: "UPDATE"}).Take(&old).Error
			if err != nil {
				return errLegacyConsoleScope
			}
			if old.External != input.External {
				return errLegacyConsoleScope
			}
			input.UploadTime = old.UploadTime
		}
		if input.External {
			if input.ExternalURL == nil {
				return legacyRejection("error.file.save")
			}
			link, err := url.Parse(*input.ExternalURL)
			if err != nil || link.Host == "" || (link.Scheme != "https" && link.Scheme != "http") {
				return legacyRejection("error.file.save")
			}
			input.FilePath = nil
		} else {
			if input.FilePath == nil || *input.FilePath == "" {
				name := path.Base(input.TmpPath)
				input.FilePath = &name
			}
			if err := checkLegacyStoredPath(tx, user, customer, *input.FilePath); err != nil {
				return err
			}
			input.ExternalURL = nil
			destination := *input.FilePath
			switch {
			case created && input.TmpPath == "":
				return legacyRejection("error.file.save")
			case input.TmpPath != "" || (old.FilePath != nil && *old.FilePath != destination):
				root, err := files.ensureCustomerRoot(customer)
				if err != nil {
					return err
				}
				change = &legacyFileMutation{root: root}
				var source *os.File
				if input.TmpPath != "" {
					source, err = files.OpenUpload(user, input.TmpPath)
				} else {
					if err := checkLegacyStoredPath(tx, user, customer, *old.FilePath); err != nil {
						return err
					}
					source, err = openLegacyRegular(root, *old.FilePath)
				}
				if err != nil {
					return legacyRejection("error.file.save")
				}
				defer source.Close()
				replacing := old.FilePath != nil && *old.FilePath == destination
				info, err := source.Stat()
				if err != nil {
					return err
				}
				added := info.Size()
				if replacing {
					if previous, err := root.Stat(destination); err == nil {
						added -= previous.Size()
					}
				}
				if err := files.checkFileQuota(tx, user, added); err != nil {
					return err
				}
				if err := change.install(destination, source, replacing); err != nil {
					return err
				}
				input.UploadTime = time.Now().UnixMilli()
				if old.FilePath != nil && !replacing && validLegacyStoredPath(*old.FilePath) {
					unused, err := files.unusedLegacyFilePath(tx, user, customer, input.ID, *old.FilePath)
					if err != nil {
						return err
					}
					if unused {
						if err := change.stash(*old.FilePath); err != nil {
							return err
						}
					}
				}
			}
		}
		values := legacyFileStorageColumns(input)
		if created {
			values["customerid"] = user.CustomerID
			id, err := insertLegacyRow(tx, "uploadedfiles", values)
			input.ID = id
			return err
		}
		if err := tx.Table("uploadedfiles").Where("id = ? AND customerid = ?", input.ID, user.CustomerID).Updates(values).Error; err != nil {
			return err
		}
		return queueAndroidStatusForFile(tx, input.ID)
	})
	if change != nil {
		change.finish(err == nil)
	}
	if errors.Is(err, fs.ErrExist) {
		err = legacyRejection("error.duplicate.file")
	}
	if err != nil {
		writeLegacyAction(c, err, "legacy-file-update")
		return
	}
	if input.TmpPath != "" && !input.External {
		if root, err := files.uploadRoot(user); err == nil {
			_ = root.Remove(input.TmpPath)
			_ = root.Remove(path.Dir(input.TmpPath))
			root.Close()
		}
	}
	if created {
		files.writeUploadedFile(c, input, customer, user.CustomerID, "")
	} else {
		legacyPublicData(c, nil)
	}
}

func (files LegacyFileWrites) writeUploadedFile(c *gin.Context, input legacyFileInput, customer legacyFileCustomerRow, customerID int, checksum string) {
	link := input.ExternalURL
	if input.FilePath != nil && !input.External {
		local := androidConfigurationFileURL(files.BaseURL, customer.directory(), *input.FilePath)
		link = &local
	}
	legacyPublicData(c, gin.H{"id": input.ID, "customerId": customerID, "filePath": input.FilePath, "description": input.Description,
		"uploadTime": input.UploadTime, "checksum": checksum, "url": link, "devicePath": input.DevicePath,
		"external": input.External, "externalUrl": input.ExternalURL, "replaceVariables": input.ReplaceVariables})
}

func (files LegacyFileWrites) unusedLegacyFilePath(tx *gorm.DB, user legacyConsoleAccount, customer legacyFileCustomerRow, id int, name string) (bool, error) {
	if err := checkLegacyStoredPath(tx, user, customer, name); err != nil {
		return false, err
	}
	fileURL := androidConfigurationFileURL(files.BaseURL, customer.directory(), name)
	encodedURL := androidConfigurationFileURL(files.BaseURL, customer.directory(), (&url.URL{Path: name}).EscapedPath())
	apkURL := androidAPKFileURL(files.BaseURL, customer.directory(), name)
	var unused bool
	err := tx.Raw(`SELECT NOT EXISTS (SELECT 1 FROM uploadedfiles WHERE id <> ? AND customerid = ? AND NOT external AND filepath = ?
		UNION ALL SELECT 1 FROM applicationversions
		WHERE ? IN (url, urlarm64, urlarmeabi) OR ? IN (url, urlarm64, urlarmeabi) OR ? IN (url, urlarm64, urlarmeabi))`,
		id, user.CustomerID, name, fileURL, encodedURL, apkURL).Row().Scan(&unused)
	return unused, err
}

func (files LegacyFileWrites) Remove(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var input legacyFileInput
	if !decodeLegacyJSON(c, &input) {
		return
	}
	var change *legacyFileMutation
	err := database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
			return err
		}
		var saved legacyConsoleFile
		err := tx.Table("uploadedfiles").Where("id = ? AND customerid = ?", input.ID, user.CustomerID).
			Clauses(clause.Locking{Strength: "UPDATE"}).Take(&saved).Error
		if err != nil {
			return errLegacyConsoleScope
		}
		var used bool
		if err := tx.Raw("SELECT EXISTS (SELECT 1 FROM icons WHERE fileid = ? UNION ALL SELECT 1 FROM configurationfiles WHERE fileid = ?)", input.ID, input.ID).Row().Scan(&used); err != nil {
			return err
		}
		if used {
			return legacyRejection("error.used.file")
		}
		if !saved.External && saved.FilePath != nil && validLegacyStoredPath(*saved.FilePath) {
			customer, err := legacyFileCustomer(tx, user)
			if err != nil {
				return err
			}
			unused, err := files.unusedLegacyFilePath(tx, user, customer, input.ID, *saved.FilePath)
			if err != nil {
				return err
			}
			if unused {
				root, err := files.customerRoot(customer)
				if err != nil && !errors.Is(err, fs.ErrNotExist) {
					return err
				}
				if root != nil {
					change = &legacyFileMutation{root: root}
					if err := change.stash(*saved.FilePath); err != nil {
						return err
					}
				}
			}
		}
		if err := tx.Exec("DELETE FROM uploadedfiles WHERE id = ? AND customerid = ?", input.ID, user.CustomerID).Error; err != nil {
			return err
		}
		return auditLegacyConsoleMutation(c, tx, user, "remove.file", gin.H{"id": input.ID})
	})
	if change != nil {
		change.finish(err == nil)
	}
	writeLegacyAction(c, err, "legacy-file-remove")
}

func (files LegacyFileWrites) DirectUpload(icon bool) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
		limit := int64(legacyUploadLimit)
		if icon {
			limit = 8 << 20
		}
		body, name, err := openLegacyMultipart(c, limit)
		if err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		defer body.Close()
		var input io.Reader = body
		var temporary *os.File
		if icon {
			data, err := io.ReadAll(body)
			if err != nil {
				c.Status(http.StatusBadRequest)
				return
			}
			imageConfig, _, err := image.DecodeConfig(bytes.NewReader(data))
			if err != nil || imageConfig.Width != imageConfig.Height || imageConfig.Width < 1 || imageConfig.Width > 4096 {
				androidSyncResponse(c, "error.icon.dimension.invalid")
				return
			}
			img, _, err := image.Decode(bytes.NewReader(data))
			if err != nil {
				c.Status(http.StatusBadRequest)
				return
			}
			resized := image.NewRGBA(image.Rect(0, 0, 144, 144))
			rect := img.Bounds()
			for y := range 144 {
				for x := range 144 {
					resized.Set(x, y, img.At(rect.Min.X+x*rect.Dx()/144, rect.Min.Y+y*rect.Dy()/144))
				}
			}
			var pixels bytes.Buffer
			if err := png.Encode(&pixels, resized); err != nil {
				legacyPublicResult(c, err, "legacy-icon-upload")
				return
			}
			input, name = &pixels, uuid.NewString()+".png"
		} else {
			// A temporary copy gives quota checking and checksumming one complete input.
			temporary, err = os.CreateTemp("", "hmdm-config-file-*")
			if err != nil {
				legacyPublicResult(c, err, "legacy-config-file-upload")
				return
			}
			defer os.Remove(temporary.Name())
			defer temporary.Close()
			if _, err = io.Copy(temporary, body); err != nil {
				c.Status(http.StatusBadRequest)
				return
			}
			if _, err = temporary.Seek(0, io.SeekStart); err != nil {
				legacyPublicResult(c, err, "legacy-config-file-upload")
				return
			}
			input = temporary
		}
		var change *legacyFileMutation
		var customer legacyFileCustomerRow
		file := legacyFileInput{FilePath: &name, UploadTime: time.Now().UnixMilli()}
		hash := md5.New()
		err = database.Transaction(func(tx *gorm.DB) error {
			if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
				return err
			}
			customer, err = legacyFileCustomer(tx, user)
			if err != nil {
				return err
			}
			root, err := files.ensureCustomerRoot(customer)
			if err != nil {
				return err
			}
			change = &legacyFileMutation{root: root}
			var size int64
			if temporary != nil {
				stat, err := temporary.Stat()
				if err != nil {
					return err
				}
				size = stat.Size()
			} else if buffer, ok := input.(*bytes.Buffer); ok {
				size = int64(buffer.Len())
			}
			replace := false
			if previous, err := root.Lstat(name); err == nil && previous.Mode().IsRegular() {
				var owned bool
				err := tx.Raw("SELECT EXISTS (SELECT 1 FROM uploadedfiles WHERE customerid = ? AND NOT external AND filepath = ?)", user.CustomerID, name).Row().Scan(&owned)
				if err != nil {
					return err
				}
				if owned {
					replace = true
					size -= previous.Size()
				}
			}
			if err := files.checkFileQuota(tx, user, size); err != nil {
				return err
			}
			if err := change.install(name, io.TeeReader(input, hash), replace); err != nil {
				return err
			}
			values := legacyFileStorageColumns(file)
			values["customerid"] = user.CustomerID
			file.ID, err = insertLegacyRow(tx, "uploadedfiles", values)
			return err
		})
		if change != nil {
			change.finish(err == nil)
		}
		if err != nil {
			writeLegacyAction(c, err, "legacy-direct-file-upload")
			return
		}
		files.writeUploadedFile(c, file, customer, user.CustomerID, hex.EncodeToString(hash.Sum(nil)))
	}
}

func (commands LegacyAndroidCommands) SaveFileConfigurations(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var input struct {
		FileID         int
		Configurations []struct {
			legacyFileConfigurationLink
			Remove bool
			Notify bool
		}
	}
	if !decodeLegacyJSON(c, &input) {
		return
	}
	err := commands.mutate(database, legacyCommand{MessageType: "configUpdated"}, func(tx *gorm.DB) ([]legacyCommandDevice, error) {
		if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
			return nil, err
		}
		var affected, notify []int
		for _, link := range input.Configurations {
			if link.FileID == 0 {
				link.FileID = input.FileID
			}
			if err := lockLegacyConfiguration(tx, user, link.ConfigurationID); err != nil {
				return nil, err
			}
			var owned bool
			if err := tx.Raw("SELECT EXISTS (SELECT 1 FROM uploadedfiles WHERE id = ? AND customerid = ?)", link.FileID, user.CustomerID).Row().Scan(&owned); err != nil {
				return nil, err
			}
			if !owned {
				return nil, errLegacyConsoleScope
			}
			affected = append(affected, link.ConfigurationID)
			if !link.Upload && link.ID != nil {
				if err := tx.Exec("DELETE FROM configurationfiles WHERE id = ? AND fileid = ? AND configurationid = ?", *link.ID, link.FileID, link.ConfigurationID).Error; err != nil {
					return nil, err
				}
			}
			if link.Upload && link.ID == nil {
				result := tx.Exec(`INSERT INTO configurationfiles (configurationid, fileid, lastupdate, remove)
					SELECT ?, f.id, 0, ? FROM uploadedfiles f WHERE f.id = ? AND f.customerid = ?
					AND NOT EXISTS (SELECT 1 FROM configurationfiles WHERE configurationid = ? AND fileid = f.id)`,
					link.ConfigurationID, link.Remove, link.FileID, user.CustomerID, link.ConfigurationID)
				if err := result.Error; err != nil {
					return nil, err
				}
			}
			if link.Notify {
				notify = append(notify, link.ConfigurationID)
			}
		}
		if err := queueAndroidStatusForConfigurations(tx, affected); err != nil {
			return nil, err
		}
		if len(notify) == 0 {
			return nil, nil
		}
		return legacyCommandTargets(tx.Table("devices d").Where("d.customerid = ? AND d.configurationid IN (?)", user.CustomerID, notify))
	})
	writeLegacyAction(c, err, "legacy-file-configurations-write")
}
