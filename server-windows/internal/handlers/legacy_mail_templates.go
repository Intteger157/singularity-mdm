package handlers

import (
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type LegacyMailTemplates struct {
	Directory                                 string
	RecoverySubject, RecoveryBody             string
	SignupSubject, SignupBody                 string
	SignupCompleteSubject, SignupCompleteBody string
}

var legacyMailLanguageCode = regexp.MustCompile(`^[a-z]{2}$`)

func legacyMailLanguage(language string) string {
	language = strings.ToLower(strings.TrimSpace(language))
	if legacyMailLanguageCode.MatchString(language) {
		return language
	}
	return "en"
}

func (settings LegacyMail) appName() string {
	if settings.AppName != "" {
		return settings.AppName
	}
	return "Headwind MDM"
}

func (settings LegacyMail) render(language, subjectPath, bodyPath string, fallback legacyMailMessage, values ...string) legacyMailMessage {
	if settings.Templates.Directory == "" {
		return fallback
	}
	root, err := os.OpenRoot(settings.Templates.Directory)
	if err != nil {
		return fallback
	}
	defer root.Close()
	values = append(values, "${baseUrl}", settings.BaseURL, "${appName}", settings.appName())
	if subject := readLegacyMailTemplate(root, subjectPath, language); subject != "" {
		fallback.Subject = strings.NewReplacer(values...).Replace(subject)
	}
	if body := readLegacyMailTemplate(root, bodyPath, language); body != "" {
		for i := 1; i < len(values); i += 2 {
			values[i] = html.EscapeString(values[i])
		}
		fallback.Body = strings.NewReplacer(values...).Replace(body)
		fallback.HTML = true
	}
	return fallback
}

func readLegacyMailTemplate(root *os.Root, pattern, language string) string {
	if pattern == "" {
		return ""
	}
	for _, lang := range []string{legacyMailLanguage(language), "en"} {
		path, err := filepath.Localize(strings.ReplaceAll(pattern, "_LANGUAGE_", lang))
		if err != nil {
			return ""
		}
		content, err := root.ReadFile(path)
		if err == nil && len(content) != 0 {
			return strings.TrimPrefix(string(content), "\ufeff")
		}
		if lang == "en" || !strings.Contains(pattern, "_LANGUAGE_") {
			break
		}
	}
	return ""
}
