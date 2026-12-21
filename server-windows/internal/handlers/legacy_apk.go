package handlers

import (
	"archive/zip"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type legacyAPKDetails struct {
	Pkg         string  `json:"pkg"`
	Name        string  `json:"name"`
	Version     string  `json:"version"`
	VersionCode int     `json:"versionCode"`
	Arch        *string `json:"arch"`
}

var legacyAndroidPackage = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)*$`)

func isLegacyAPK(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".apk" || ext == ".xapk"
}

func readLegacyAPK(file *os.File, name string) (legacyAPKDetails, error) {
	info, err := file.Stat()
	if err != nil {
		return legacyAPKDetails{}, err
	}
	return inspectLegacyAPK(file, info.Size(), name)
}

func inspectLegacyAPK(file io.ReaderAt, size int64, name string) (legacyAPKDetails, error) {
	if !isLegacyAPK(name) || size > legacyUploadLimit {
		return legacyAPKDetails{}, legacyRejection("error.internal.server")
	}
	if strings.EqualFold(path.Ext(name), ".xapk") {
		archive, err := zip.NewReader(file, size)
		if err != nil {
			return legacyAPKDetails{}, err
		}
		var base *zip.File
		arm64, armeabi := false, false
		for _, entry := range archive.File {
			if entry.FileInfo().IsDir() || !strings.EqualFold(path.Ext(entry.Name), ".apk") {
				continue
			}
			name := strings.ToLower(path.Base(entry.Name))
			arm64 = arm64 || strings.Contains(name, "arm64")
			armeabi = armeabi || strings.Contains(name, "armeabi")
			if name == "base.apk" || base == nil ||
				(!strings.EqualFold(path.Base(base.Name), "base.apk") && entry.UncompressedSize64 > base.UncompressedSize64) {
				base = entry
			}
		}
		if base == nil || base.UncompressedSize64 > legacyUploadLimit {
			return legacyAPKDetails{}, legacyRejection("error.internal.server")
		}
		embedded, err := base.Open()
		if err != nil {
			return legacyAPKDetails{}, err
		}
		defer embedded.Close()
		// Copy only the base APK, using disk for the random access parser.
		temp, err := os.CreateTemp("", "hmdm-xapk-*")
		if err != nil {
			return legacyAPKDetails{}, err
		}
		defer os.Remove(temp.Name())
		defer temp.Close()
		size, err := io.Copy(temp, io.LimitReader(embedded, legacyUploadLimit+1))
		if err != nil || size > legacyUploadLimit {
			return legacyAPKDetails{}, legacyRejection("error.internal.server")
		}
		result, err := legacyAPKManifest(temp, size)
		if arm64 || armeabi {
			result.Arch = legacyAPKArch(arm64, armeabi)
		}
		return result, err
	}
	return legacyAPKManifest(file, size)
}

func legacyAPKManifest(file io.ReaderAt, size int64) (legacyAPKDetails, error) {
	var details legacyAPKDetails
	archive, err := zip.NewReader(file, size)
	if err != nil {
		return details, err
	}
	var manifest []byte
	arm64, armeabi := false, false
	for _, entry := range archive.File {
		arm64 = arm64 || strings.HasPrefix(entry.Name, "lib/arm64-v8a/")
		armeabi = armeabi || strings.HasPrefix(entry.Name, "lib/armeabi-v7a/")
		if entry.Name != "AndroidManifest.xml" {
			continue
		}
		const manifestLimit = 2 << 20
		if manifest != nil || entry.UncompressedSize64 > manifestLimit {
			return details, legacyRejection("error.internal.server")
		}
		source, err := entry.Open()
		if err != nil {
			return details, err
		}
		manifest, err = io.ReadAll(io.LimitReader(source, manifestLimit+1))
		source.Close()
		if err != nil || len(manifest) > manifestLimit {
			return details, legacyRejection("error.internal.server")
		}
	}
	details = readLegacyBinaryManifest(manifest)
	details.Arch = legacyAPKArch(arm64, armeabi)
	if len(details.Pkg) > 100 || !legacyAndroidPackage.MatchString(details.Pkg) || details.Version == "" || len(details.Version) > 50 {
		return legacyAPKDetails{}, legacyRejection("error.internal.server")
	}
	return details, nil
}

// Read the package, version and literal application label from Android's
// binary XML. Resource-backed labels fall back to the package name.
func readLegacyBinaryManifest(data []byte) legacyAPKDetails {
	const (
		xmlChunk         = 0x0003
		stringPool       = 0x0001
		startElement     = 0x0102
		androidNamespace = "http://schemas.android.com/apk/res/android"
	)
	read16, read32 := binary.LittleEndian.Uint16, binary.LittleEndian.Uint32
	if len(data) < 8 || read16(data) != xmlChunk || int(read32(data[4:])) != len(data) {
		return legacyAPKDetails{}
	}
	var result legacyAPKDetails
	var stringsChunk []byte
	offset := int(read16(data[2:]))
	if offset < 8 {
		return result
	}
	for offset < len(data) {
		if len(data)-offset < 8 {
			return legacyAPKDetails{}
		}
		chunk := data[offset:]
		header, size := int(read16(chunk[2:])), int(read32(chunk[4:]))
		if header < 8 || size < header || size > len(chunk) {
			return legacyAPKDetails{}
		}
		chunk = chunk[:size]
		offset += size
		switch read16(chunk) {
		case stringPool:
			if stringsChunk != nil {
				return legacyAPKDetails{}
			}
			stringsChunk = chunk
		case startElement:
			if header != 16 || len(chunk) < 36 {
				return legacyAPKDetails{}
			}
			tag := readLegacyManifestString(stringsChunk, read32(chunk[20:]))
			if tag != "manifest" && tag != "application" {
				continue
			}
			start, stride, count := 16+int(read16(chunk[24:])), int(read16(chunk[26:])), int(read16(chunk[28:]))
			if start < 36 || start > size || stride < 20 || count > (size-start)/stride || count > 256 {
				return legacyAPKDetails{}
			}
			for i := 0; i < count; i++ {
				attr := chunk[start+i*stride:]
				name := readLegacyManifestString(stringsChunk, read32(attr[4:]))
				namespace := read32(attr)
				if tag == "manifest" && name == "package" && namespace == ^uint32(0) && attr[15] == 3 {
					result.Pkg = readLegacyManifestString(stringsChunk, read32(attr[16:]))
					continue
				}
				if readLegacyManifestString(stringsChunk, namespace) != androidNamespace {
					continue
				}
				switch {
				case tag == "manifest" && name == "versionName" && attr[15] == 3:
					result.Version = readLegacyManifestString(stringsChunk, read32(attr[16:]))
				case tag == "manifest" && name == "versionCode" && (attr[15] == 0x10 || attr[15] == 0x11):
					result.VersionCode = int(int32(read32(attr[16:])))
				case tag == "manifest" && name == "versionCode" && attr[15] == 3:
					code, _ := strconv.ParseInt(readLegacyManifestString(stringsChunk, read32(attr[16:])), 10, 32)
					result.VersionCode = int(code)
				case tag == "application" && name == "label" && attr[15] == 3:
					result.Name = readLegacyManifestString(stringsChunk, read32(attr[16:]))
				}
			}
		}
	}
	if result.Name == "" {
		result.Name = result.Pkg
	}
	return result
}

func readLegacyManifestString(pool []byte, index uint32) string {
	if len(pool) < 28 {
		return ""
	}
	read16, read32 := binary.LittleEndian.Uint16, binary.LittleEndian.Uint32
	header, count, start := int(read16(pool[2:])), int(read32(pool[8:])), int(read32(pool[20:]))
	if header < 28 || start < header || start > len(pool) || count < 0 || count > (start-header)/4 || uint64(index) >= uint64(count) {
		return ""
	}
	offset := start + int(read32(pool[header+int(index)*4:]))
	if offset < start || offset >= len(pool) {
		return ""
	}
	tail := pool[offset:]
	if read32(pool[16:])&0x100 != 0 {
		_, width := legacyUTF8Length(tail)
		length, width2 := legacyUTF8Length(tail[width:])
		prefix := width + width2
		if width == 0 || width2 == 0 || length > 4096 || length >= len(tail)-prefix || tail[prefix+length] != 0 {
			return ""
		}
		return string(tail[prefix : prefix+length])
	}
	if len(tail) < 4 {
		return ""
	}
	length, prefix := int(read16(tail)), 2
	if length&0x8000 != 0 {
		length, prefix = ((length&0x7fff)<<16)|int(read16(tail[2:])), 4
	}
	if length > 4096 || len(tail)-prefix < (length+1)*2 || read16(tail[prefix+length*2:]) != 0 {
		return ""
	}
	words := make([]uint16, length)
	for i := range words {
		words[i] = read16(tail[prefix+i*2:])
	}
	return string(utf16.Decode(words))
}

func legacyUTF8Length(value []byte) (length, width int) {
	if len(value) == 0 {
		return 0, 0
	}
	if value[0]&0x80 == 0 {
		return int(value[0]), 1
	}
	if len(value) < 2 {
		return 0, 0
	}
	return int(value[0]&0x7f)<<8 | int(value[1]), 2
}

func legacyAPKArch(arm64, armeabi bool) *string {
	if arm64 == armeabi {
		return nil
	}
	arch := "armeabi"
	if arm64 {
		arch = "arm64"
	}
	return &arch
}

func legacyInspectApplicationUpload(database *gorm.DB, user legacyConsoleAccount, root *os.Root, name string, result gin.H) error {
	file, err := openLegacyRegular(root, name)
	if err != nil {
		return err
	}
	defer file.Close()
	details, err := readLegacyAPK(file, name)
	if err != nil {
		return err
	}
	result["fileDetails"] = details
	var versions []legacyConsoleApplicationVersion
	err = database.Table("applicationversions v").Select("v.*").
		Joins("JOIN applications a ON a.id = v.applicationid").
		Joins("JOIN customers owner ON owner.id = a.customerid").
		Where("(a.customerid = ? OR owner.master) AND a.pkg = ? AND (v.version = ? OR (? <> 0 AND v.versioncode = ?))",
			user.CustomerID, details.Pkg, details.Version, details.VersionCode, details.VersionCode).
		Order(fmt.Sprintf("a.customerid = %d DESC, v.id", user.CustomerID)).Find(&versions).Error
	if err != nil {
		return err
	}
	for _, version := range versions {
		if version.Version != details.Version {
			return legacyRejection("form.application.version.code.exists")
		}
	}
	if len(versions) > 0 {
		version := versions[0]
		switch {
		case details.Arch == nil:
			result["exists"] = true
		case *details.Arch == "armeabi":
			result["exists"], result["complete"] = !version.Split || version.URLArmeabi != nil, version.URLArm64 != nil
		case *details.Arch == "arm64":
			result["exists"], result["complete"] = !version.Split || version.URLArm64 != nil, version.URLArmeabi != nil
		}
	}
	var app legacyConsoleApplication
	err = legacyApplicationCatalog(database).Where("(a.customerid = ? OR owner.master) AND a.pkg = ?", user.CustomerID, details.Pkg).
		Order(fmt.Sprintf("a.customerid = %d DESC, a.id", user.CustomerID)).Limit(1).Find(&app).Error
	if app.ID > 0 {
		result["application"] = app
	}
	return err
}
